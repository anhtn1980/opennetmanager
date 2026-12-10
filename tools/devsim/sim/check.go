package sim

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/anhtn1980/opennetmanager/tools/devsim/fixture"
)

// access is one way to reach a fixture with the net-snmp tools.
type access struct {
	version, community string
	user               *fixture.User
}

func (a access) String() string {
	if a.user != nil {
		return "v3 " + a.user.Level + " user " + a.user.Name
	}
	return "v" + a.version + " community " + a.community
}

var netsnmpAuth = map[string]string{
	"md5": "MD5", "sha1": "SHA", "sha224": "SHA-224", "sha256": "SHA-256", "sha384": "SHA-384", "sha512": "SHA-512",
}

var netsnmpPriv = map[string]string{"des": "DES", "aes128": "AES", "aes192": "AES-192", "aes256": "AES-256"}

func (a access) args() []string {
	if a.user == nil {
		return []string{"-v", a.version, "-c", a.community}
	}
	u := a.user
	level := map[string]string{fixture.NoAuthNoPriv: "noAuthNoPriv", fixture.AuthNoPriv: "authNoPriv", fixture.AuthPriv: "authPriv"}[u.Level]
	out := []string{"-v", "3", "-l", level, "-u", u.Name}
	if u.Level != fixture.NoAuthNoPriv {
		out = append(out, "-a", netsnmpAuth[u.Auth], "-A", u.AuthPass)
	}
	if u.Level == fixture.AuthPriv {
		out = append(out, "-x", netsnmpPriv[u.Priv], "-X", u.PrivPass)
	}
	return out
}

// credentials lists v1 and v2c for every community, then every v3 user.
func credentials(f *fixture.Fixture) []access {
	snmp := f.Spec.Endpoints.SNMP
	var out []access
	for _, c := range snmp.Communities {
		out = append(out, access{version: "1", community: c}, access{version: "2c", community: c})
	}
	for i := range snmp.Users {
		out = append(out, access{version: "3", user: &snmp.Users[i]})
	}
	return out
}

const (
	sysDescr    = "1.3.6.1.2.1.1.1.0"
	sysObjectID = "1.3.6.1.2.1.1.2.0"
	sysName     = "1.3.6.1.2.1.1.5.0"
	ifTable     = "1.3.6.1.2.1.2"
	ifXTable    = "1.3.6.1.2.1.31"
)

// Checker queries a running simulator and compares the answers with the
// fixtures. It runs on a host attached to the simulator networks.
type Checker struct {
	Out io.Writer
	// snmp runs a net-snmp tool and returns its standard output.
	snmp func(ctx context.Context, tool string, args ...string) (string, error)
}

// NewChecker uses the net-snmp tools found on PATH.
func NewChecker(out io.Writer) *Checker {
	return &Checker{Out: out, snmp: func(ctx context.Context, tool string, args ...string) (string, error) {
		var stdout, stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, tool, args...)
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		// Without MIB files names stay numeric and no warning is printed.
		cmd.Env = append(os.Environ(), "MIBS=")
		if err := cmd.Run(); err != nil {
			return stdout.String(), fmt.Errorf("%s: %w: %s", tool, err, strings.TrimSpace(stderr.String()))
		}
		return stdout.String(), nil
	}}
}

// query runs a tool with numeric OIDs, bare values and strings in hexadecimal,
// and returns the values by OID.
func (c *Checker) query(ctx context.Context, tool string, a access, address string, oids ...string) (map[string]string, error) {
	args := append(a.args(), "-t", "2", "-r", "2", "-O", "n", "-O", "q", "-O", "e", "-O", "t", "-O", "U", "-O", "x", address)
	out, err := c.snmp(ctx, tool, append(args, oids...)...)
	if err != nil {
		return nil, err
	}
	return parseOutput(out), nil
}

// parseOutput reads "-Onq" output. A long hexadecimal string is quoted and
// continues on the following lines. A walk that reaches the end of the data adds
// a notice, on a line of its own or in place of a value.
func parseOutput(out string) map[string]string {
	values := map[string]string{}
	open := "" // OID of a quoted value that has not ended yet
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case open != "":
			values[open] += " " + line
		case strings.HasPrefix(line, "."):
			name, value, _ := strings.Cut(line[1:], " ")
			if strings.HasPrefix(value, "No more variables") {
				continue
			}
			open = name
			values[name] = strings.TrimSpace(value)
		default:
			continue
		}
		if v := values[open]; !strings.HasPrefix(v, `"`) || len(v) > 1 && strings.HasSuffix(v, `"`) {
			open = ""
		}
	}
	return values
}

// matches compares a printed value with a fixture record.
func matches(r fixture.Record, printed string) error {
	want := r.Value
	switch r.Tag {
	case "4", "4x":
		b, err := r.Bytes()
		if err != nil {
			return err
		}
		got, err := hex.DecodeString(strings.Join(strings.Fields(strings.Trim(printed, `"`)), ""))
		if err != nil || !bytes.Equal(got, b) {
			return fmt.Errorf("%s: got %q, want the octets %q", r.OID, printed, b)
		}
		return nil
	case "6":
		printed = strings.TrimPrefix(printed, ".")
	case "64x":
		b, err := r.Bytes()
		if err != nil || len(b) != 4 {
			return fmt.Errorf("%s: bad IpAddress %q", r.OID, r.Value)
		}
		want = fmt.Sprintf("%d.%d.%d.%d", b[0], b[1], b[2], b[3])
	}
	if printed != want {
		return fmt.Errorf("%s: got %q, want %q", r.OID, printed, want)
	}
	return nil
}

func under(records []fixture.Record, prefix string) []fixture.Record {
	var out []fixture.Record
	for _, r := range records {
		if strings.HasPrefix(r.OID, prefix+".") {
			out = append(out, r)
		}
	}
	return out
}

// check runs every query of one fixture with one credential.
func (c *Checker) check(ctx context.Context, f *fixture.Fixture, a access) error {
	address := f.Address.String()
	var system []fixture.Record
	for _, r := range f.Records {
		if r.OID == sysDescr || r.OID == sysObjectID || r.OID == sysName {
			system = append(system, r)
		}
	}
	if len(system) != 3 {
		return errors.New("the fixture must define sysDescr, sysObjectID and sysName")
	}
	got, err := c.query(ctx, "snmpget", a, address, sysDescr, sysObjectID, sysName)
	if err != nil {
		return err
	}
	for _, r := range system {
		if err := matches(r, got[r.OID]); err != nil {
			return err
		}
	}
	walked := 0
	for _, table := range []string{ifTable, ifXTable} {
		want := under(f.Records, table)
		if a.version == "1" {
			// SNMPv1 has no Counter64.
			var v1 []fixture.Record
			for _, r := range want {
				if r.Tag != "70" {
					v1 = append(v1, r)
				}
			}
			want = v1
		}
		if len(want) == 0 {
			return fmt.Errorf("the fixture has no records under %s", table)
		}
		got, err := c.query(ctx, "snmpwalk", a, address, table)
		if err != nil {
			return err
		}
		if len(got) != len(want) {
			return fmt.Errorf("walk of %s returned %d values, want %d", table, len(got), len(want))
		}
		for _, r := range want {
			if err := matches(r, got[r.OID]); err != nil {
				return err
			}
		}
		walked += len(want)
	}
	fmt.Fprintf(c.Out, "ok   %s %-18s %s: sysDescr, sysObjectID, sysName and %d IF-MIB values\n", address, f.Spec.ID, a, walked)
	return nil
}

// refused expects a query with wrong credentials to fail.
func (c *Checker) refused(ctx context.Context, f *fixture.Fixture, a access, what string) error {
	args := append(a.args(), "-t", "1", "-r", "0", f.Address.String(), sysDescr)
	if _, err := c.snmp(ctx, "snmpget", args...); err == nil {
		return fmt.Errorf("%s: a %s was accepted", f.Address, what)
	}
	fmt.Fprintf(c.Out, "ok   %s %-18s refuses a %s\n", f.Address, f.Spec.ID, what)
	return nil
}

// Check verifies every fixture with every credential. Each fixture must offer a
// community and an authPriv user.
func (c *Checker) Check(ctx context.Context, fixtures []*fixture.Fixture) error {
	var errs []error
	for _, f := range fixtures {
		var private *fixture.User
		for i, u := range f.Spec.Endpoints.SNMP.Users {
			if u.Level == fixture.AuthPriv {
				private = &f.Spec.Endpoints.SNMP.Users[i]
			}
		}
		if private == nil || len(f.Spec.Endpoints.SNMP.Communities) == 0 {
			errs = append(errs, fmt.Errorf("%s: the check needs a community and an auth_priv user", f.Dir))
			continue
		}
		for _, a := range credentials(f) {
			if err := c.check(ctx, f, a); err != nil {
				errs = append(errs, fmt.Errorf("%s %s with %s: %w", f.Address, f.Spec.ID, a, err))
			}
		}
		wrong := *private
		wrong.AuthPass += "-wrong"
		errs = append(errs,
			c.refused(ctx, f, access{version: "2c", community: "test-wrong-community"}, "wrong community"),
			c.refused(ctx, f, access{version: "3", user: &wrong}, "wrong v3 passphrase"))
	}
	return errors.Join(errs...)
}

// defaultRoute reports whether /proc/net/route content has an IPv4 default route.
func defaultRoute(table string) bool {
	for _, line := range strings.Split(table, "\n") {
		if f := strings.Fields(line); len(f) > 7 && f[1] == "00000000" && f[7] == "00000000" {
			return true
		}
	}
	return false
}

// CheckIsolation fails when this host can route beyond its own networks.
func CheckIsolation(out io.Writer) error {
	table, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return err
	}
	if defaultRoute(string(table)) {
		return errors.New("a default route exists: the simulator networks are not isolated")
	}
	fmt.Fprintln(out, "ok   no default route: nothing beyond the simulator networks is routable")
	return nil
}
