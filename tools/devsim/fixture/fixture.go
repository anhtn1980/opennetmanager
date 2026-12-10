// Package fixture loads device simulator fixtures (SPEC-003 section 3.16). A
// fixture is only returned when its descriptor satisfies
// schemas/simulator-fixture.schema.json and its files pass the sanitisation
// rules: synthetic data, documentation addresses and test-only credentials.
package fixture

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"gopkg.in/yaml.v3"
)

// Descriptor is the part of fixture.yaml the SNMP simulator uses.
type Descriptor struct {
	ID     string `json:"id"`
	Device struct {
		SysObjectID string `json:"sys_object_id"`
	} `json:"device"`
	Address   string `json:"address"`
	Endpoints struct {
		SNMP *SNMP `json:"snmp"`
		// Only their presence matters: they are refused.
		SSH  json.RawMessage `json:"ssh"`
		HTTP json.RawMessage `json:"http"`
	} `json:"endpoints"`
	Sanitization struct {
		Synthetic bool `json:"synthetic"`
	} `json:"sanitization"`
}

// SNMP is the SNMP endpoint of a fixture.
type SNMP struct {
	Data        string   `json:"data"`
	Communities []string `json:"v2c_communities"` // accepted for v1 and v2c
	Users       []User   `json:"v3_users"`
}

// User is an SNMPv3 USM user.
type User struct {
	Name     string `json:"username"`
	Level    string `json:"security_level"`
	Auth     string `json:"auth_protocol"`
	AuthPass string `json:"auth_passphrase"`
	Priv     string `json:"priv_protocol"`
	PrivPass string `json:"priv_passphrase"`
}

// Security levels of User.Level.
const (
	NoAuthNoPriv = "no_auth_no_priv"
	AuthNoPriv   = "auth_no_priv"
	AuthPriv     = "auth_priv"
)

// Fixture is a validated fixture that has an SNMP endpoint.
type Fixture struct {
	Dir     string
	Address netip.Addr
	Spec    Descriptor
	Records []Record // sorted by OID, as in the .snmprec file
}

// Schema validates fixture descriptors.
type Schema struct{ schema openapi3.Schema }

// LoadSchema reads schemas/simulator-fixture.schema.json.
func LoadSchema(path string) (*Schema, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s := &Schema{}
	if err := json.Unmarshal(data, &s.schema); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

func (s *Schema) validate(doc any) error {
	return s.schema.VisitJSON(doc, openapi3.EnableJSONSchema2020())
}

// LoadAll loads every directory below root as a fixture. Identifiers and
// addresses must be unique. Fixtures are returned in address order.
func (s *Schema) LoadAll(root string) ([]*Fixture, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var out []*Fixture
	seen := map[string]string{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		f, err := s.Load(filepath.Join(root, e.Name()))
		if err != nil {
			return nil, err
		}
		for _, key := range []string{"id " + f.Spec.ID, "address " + f.Address.String()} {
			if other, ok := seen[key]; ok {
				return nil, fmt.Errorf("%s: %s is already used by %s", f.Dir, key, other)
			}
			seen[key] = f.Dir
		}
		out = append(out, f)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s: no fixtures", root)
	}
	slices.SortFunc(out, func(a, b *Fixture) int { return a.Address.Compare(b.Address) })
	return out, nil
}

// Load loads and checks one fixture directory.
func (s *Schema) Load(dir string) (*Fixture, error) {
	f, err := s.load(dir)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	return f, nil
}

func (s *Schema) load(dir string) (*Fixture, error) {
	files, err := readFiles(dir)
	if err != nil {
		return nil, err
	}
	raw, yamlOK := files["fixture.yaml"]
	if js, ok := files["fixture.json"]; ok {
		if yamlOK {
			return nil, errors.New("both fixture.yaml and fixture.json exist")
		}
		raw = js
	} else if !yamlOK {
		return nil, errors.New("no fixture.yaml or fixture.json")
	}
	f := &Fixture{Dir: dir}
	if err := s.decode(raw, &f.Spec); err != nil {
		return nil, fmt.Errorf("descriptor: %w", err)
	}
	if !f.Spec.Sanitization.Synthetic {
		return nil, errors.New("sanitization.synthetic must be true")
	}
	if f.Address, err = checkAddress(f.Spec.Address); err != nil {
		return nil, err
	}
	if err := checkOID(f.Spec.Device.SysObjectID); err != nil {
		return nil, fmt.Errorf("device.sys_object_id: %w", err)
	}
	// The schema allows SSH and HTTP endpoints, but nothing here checks that their
	// credentials are test values.
	if f.Spec.Endpoints.SSH != nil || f.Spec.Endpoints.HTTP != nil {
		return nil, errors.New("endpoints.ssh and endpoints.http are not supported before M4")
	}
	snmp := f.Spec.Endpoints.SNMP
	if snmp == nil {
		return nil, errors.New("no snmp endpoint: this simulator serves SNMP only")
	}
	if err := checkCredentials(snmp); err != nil {
		return nil, err
	}
	data, ok := files[snmp.Data]
	if !ok {
		return nil, fmt.Errorf("data file %s does not exist", snmp.Data)
	}
	for name, content := range files {
		if strings.HasSuffix(name, ".snmprec") {
			records, err := parseRecords(content)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			if name == snmp.Data {
				f.Records = records
			}
		} else if err := checkText(string(content)); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	if len(f.Records) == 0 {
		return nil, fmt.Errorf("data file %s has no records (%d bytes)", snmp.Data, len(data))
	}
	return f, nil
}

// decode parses one YAML (or JSON) document, validates it against the schema and
// fills d.
func (s *Schema) decode(raw []byte, d *Descriptor) error {
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	var node any
	if err := dec.Decode(&node); err != nil {
		return err
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return errors.New("more than one YAML document")
	}
	js, err := json.Marshal(node)
	if err != nil {
		return err
	}
	var doc any
	if err := json.Unmarshal(js, &doc); err != nil {
		return err
	}
	if err := s.validate(doc); err != nil {
		// The validator's own messages quote the document, credentials included,
		// so err is neither wrapped nor printed.
		return fmt.Errorf("does not match the schema: %s", strings.Join(schemaFailures(err), "; "))
	}
	return json.Unmarshal(js, d)
}

// schemaFailures reports where a document failed and on which schema keyword,
// without any of its values.
func schemaFailures(err error) []string {
	var out []string
	var walk func(error)
	walk = func(err error) {
		// A schema error that groups others holds them in a MultiError further
		// down its chain; only the innermost failures are reported.
		var group openapi3.MultiError
		var failure *openapi3.SchemaError
		switch {
		case errors.As(err, &group):
			for _, e := range group {
				walk(e)
			}
		case errors.As(err, &failure):
			out = append(out, fmt.Sprintf("at %q: %q", "/"+strings.Join(failure.JSONPointer(), "/"), failure.SchemaField))
		}
	}
	walk(err)
	if len(out) == 0 {
		return []string{"no detail available"}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

const maxFileSize = 16 << 20

// readFiles returns every file of a fixture by slash-separated relative path.
// Links and other special files are refused.
func readFiles(dir string) (map[string][]byte, error) {
	files := map[string][]byte{}
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > maxFileSize {
			return fmt.Errorf("%s: not a regular file of at most %d bytes", path, maxFileSize)
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		files[filepath.ToSlash(rel)] = data
		return err
	})
	return files, err
}

var credential = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// testOnly rejects values that do not announce themselves as test values. The
// character set also keeps them safe as simulator command-line arguments.
func testOnly(field, value string, minLen int) error {
	if len(value) < minLen || !credential.MatchString(value) || !strings.Contains(value, "test") {
		// The value is not echoed: it might be a real credential.
		return fmt.Errorf("%s must be a test-only value: %d to 64 characters of [A-Za-z0-9._-] containing \"test\"", field, minLen)
	}
	return nil
}

func checkCredentials(s *SNMP) error {
	if len(s.Communities) == 0 && len(s.Users) == 0 {
		return errors.New("snmp: no community and no v3 user")
	}
	for i, c := range s.Communities {
		if err := testOnly(fmt.Sprintf("v2c_communities[%d]", i), c, 1); err != nil {
			return err
		}
	}
	names := map[string]bool{}
	for i, u := range s.Users {
		field := fmt.Sprintf("v3_users[%d]", i)
		if err := testOnly(field+".username", u.Name, 1); err != nil {
			return err
		}
		if names[u.Name] {
			return fmt.Errorf("%s: duplicate username", field)
		}
		names[u.Name] = true
		auth, priv := u.Level != NoAuthNoPriv, u.Level == AuthPriv
		if (u.Auth != "") != auth || (u.AuthPass != "") != auth || (u.Priv != "") != priv || (u.PrivPass != "") != priv {
			return fmt.Errorf("%s: protocols and passphrases do not match security_level %s", field, u.Level)
		}
		if auth {
			if err := testOnly(field+".auth_passphrase", u.AuthPass, 8); err != nil {
				return err
			}
		}
		if priv {
			if err := testOnly(field+".priv_passphrase", u.PrivPass, 8); err != nil {
				return err
			}
		}
	}
	return nil
}
