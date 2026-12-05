// Package sim runs fixtures in the simulator container and checks them with the
// net-snmp command-line tools.
package sim

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/anhtn1980/opennetmanager/tools/devsim/fixture"
)

// subnets are the documentation ranges the simulator serves, one Docker network
// each.
var subnets = []netip.Prefix{
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
}

// mountDir is where the rendered files are inside the simulator container.
const mountDir = "/sim"

// defaultContext is the data file name snmpsim needs to answer SNMPv3 requests
// with an empty context name. snmpsim also accepts the empty community for it.
const defaultContext = "self"

// engineID is a stable SNMP engine ID: enterprise 32473, format 1 (IPv4).
func engineID(a netip.Addr) string {
	b := a.As4()
	return "80007ed901" + hex.EncodeToString(b[:])
}

var authNames = map[string]string{
	"md5": "MD5", "sha1": "SHA", "sha224": "SHA224", "sha256": "SHA256", "sha384": "SHA384", "sha512": "SHA512",
}

var privNames = map[string]string{"des": "DES", "aes128": "AES128", "aes192": "AES192", "aes256": "AES256"}

// Render writes the files the simulator container starts from into dir:
//
//	addresses            one fixture address per line
//	args                 one snmpsim-command-responder argument per line
//	engines/<address>/   data directory of the SNMP engine of one fixture
//
// Each fixture gets its own engine, so its users and communities are only valid
// on its own address.
func Render(fixtures []*fixture.Fixture, dir string) error {
	var addresses, args []string
	args = append(args, "--process-user=nobody", "--process-group=nogroup", "--cache-dir=/tmp/snmpsim")
	for _, f := range fixtures {
		addr := f.Address.String()
		rel := filepath.Join("engines", addr)
		var data strings.Builder
		for _, r := range f.Records {
			fmt.Fprintf(&data, "%s|%s|%s\n", r.OID, r.Tag, r.Value)
		}
		snmp := f.Spec.Endpoints.SNMP
		for _, name := range append([]string{defaultContext}, snmp.Communities...) {
			if err := write(filepath.Join(dir, rel, name+".snmprec"), data.String()); err != nil {
				return err
			}
		}
		addresses = append(addresses, addr)
		args = append(args, "--v3-engine-id", engineID(f.Address), "--data-dir", mountDir+"/engines/"+addr)
		users := snmp.Users
		if len(users) == 0 {
			// Without any user snmpsim adds a default one with known keys.
			locked, err := lockedUser()
			if err != nil {
				return err
			}
			users = []fixture.User{locked}
		}
		for _, u := range users {
			args = append(args, "--v3-user", u.Name)
			if u.Level != fixture.NoAuthNoPriv {
				args = append(args, "--v3-auth-proto", authNames[u.Auth], "--v3-auth-key", u.AuthPass)
			}
			if u.Level == fixture.AuthPriv {
				args = append(args, "--v3-priv-proto", privNames[u.Priv], "--v3-priv-key", u.PrivPass)
			}
		}
		args = append(args, "--agent-udpv4-endpoint", addr+":161")
	}
	if err := write(filepath.Join(dir, "addresses"), strings.Join(addresses, "\n")+"\n"); err != nil {
		return err
	}
	return write(filepath.Join(dir, "args"), strings.Join(args, "\n")+"\n")
}

func lockedUser() (fixture.User, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return fixture.User{}, err
	}
	return fixture.User{
		Name: "onm-test-locked", Level: fixture.AuthPriv,
		Auth: "sha256", AuthPass: hex.EncodeToString(b[:16]),
		Priv: "aes128", PrivPass: hex.EncodeToString(b[16:]),
	}, nil
}

// write creates a file readable by the unprivileged simulator user.
func write(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

// ranges reports whether every fixture lies in one of the served subnets.
func ranges(fixtures []*fixture.Fixture) error {
	for _, f := range fixtures {
		if !slices.ContainsFunc(subnets, func(p netip.Prefix) bool { return p.Contains(f.Address) }) {
			return fmt.Errorf("%s: no simulator network for %s", f.Dir, f.Address)
		}
	}
	return nil
}
