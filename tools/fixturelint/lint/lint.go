// Package lint keeps test fixtures synthetic (SEC-085, SPEC-003 section 3.16).
// Every fixture directory must pass the simulator's own loader
// (tools/devsim/fixture: schema, sanitization.synthetic, documentation
// addresses, test-only credentials). On top of that, every file below the
// given roots is checked for addresses outside the documentation ranges,
// including addresses and MACs encoded in SNMP table indexes, MAC addresses
// outside 00:00:5e:00:53:xx and the locally administered range, host names
// outside the example domains and real-looking secrets.
package lint

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/anhtn1980/opennetmanager/tools/devsim/fixture"
)

// Finding is one problem in one file. Values that might be secrets are never
// quoted.
type Finding struct {
	Path string
	Line int // 0 when the problem concerns the whole file or directory
	Msg  string
}

func (f Finding) String() string {
	if f.Line > 0 {
		return fmt.Sprintf("%s:%d: %s", f.Path, f.Line, f.Msg)
	}
	return fmt.Sprintf("%s: %s", f.Path, f.Msg)
}

// Linter checks fixture trees.
type Linter struct {
	schema   *fixture.Schema
	findings []Finding
}

// New reads the fixture schema.
func New(schemaPath string) (*Linter, error) {
	s, err := fixture.LoadSchema(schemaPath)
	if err != nil {
		return nil, err
	}
	return &Linter{schema: s}, nil
}

const maxFileSize = 16 << 20

// Run checks every root and returns the findings, sorted.
func (l *Linter) Run(roots ...string) ([]Finding, error) {
	l.findings = nil
	for _, root := range roots {
		if err := l.root(root); err != nil {
			return nil, err
		}
	}
	sort.SliceStable(l.findings, func(i, j int) bool {
		a, b := l.findings[i], l.findings[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Line < b.Line
	})
	return l.findings, nil
}

func (l *Linter) add(path string, line int, format string, args ...any) {
	l.findings = append(l.findings, Finding{filepath.ToSlash(path), line, fmt.Sprintf(format, args...)})
}

func isFixtureDir(dir string) bool {
	for _, name := range []string{"fixture.yaml", "fixture.json"} {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

func (l *Linter) root(root string) error {
	sets := map[string]bool{}
	failed := map[string]bool{} // sets with a refused fixture, already reported
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			if path != root && isFixtureDir(path) {
				sets[filepath.Dir(path)] = true
				if _, err := l.schema.Load(path); err != nil {
					failed[filepath.Dir(path)] = true
					// The loader never quotes credential values.
					l.add(path, 0, "fixture refused by the simulator loader: %s", strings.TrimPrefix(err.Error(), path+": "))
				}
			}
			return nil
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			l.add(path, 0, "not a regular file (links are not allowed)")
			return nil
		}
		if info.Size() > maxFileSize {
			l.add(path, 0, "larger than %d bytes: generate it instead of committing it", maxFileSize)
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		l.file(path, data)
		return nil
	})
	if err != nil {
		return err
	}
	// A set is a directory of fixtures the simulator serves together: identifiers
	// and addresses must be unique and nothing else may be in it.
	for dir := range sets {
		if failed[dir] {
			continue
		}
		if _, err := l.schema.LoadAll(dir); err != nil {
			l.add(dir, 0, "fixture set refused by the simulator loader: %s", trimDir(err.Error(), dir))
		}
	}
	return nil
}

func trimDir(msg, dir string) string { return strings.TrimPrefix(msg, dir+": ") }

func (l *Linter) file(path string, data []byte) {
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		l.add(path, 0, "binary file: fixtures must be text (write binary SNMP values as tag 4x)")
		return
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	snmprec := strings.HasSuffix(path, ".snmprec")
	for i, line := range strings.Split(text, "\n") {
		if snmprec {
			l.record(path, i+1, line)
			continue
		}
		for _, msg := range checkText(line) {
			l.add(path, i+1, "%s", msg)
		}
		for _, msg := range checkSecrets(line) {
			l.add(path, i+1, "%s", msg)
		}
	}
}

// record checks one OID|TAG|VALUE line: the OID index, then the value as text.
func (l *Linter) record(path string, n int, line string) {
	if line == "" {
		return
	}
	parts := strings.SplitN(line, "|", 3)
	if len(parts) != 3 {
		l.add(path, n, "not an OID|TAG|VALUE record")
		return
	}
	oid, tag, value := parts[0], parts[1], parts[2]
	for _, msg := range checkIndex(oid) {
		l.add(path, n, "%s", msg)
	}
	switch tag {
	case "4x", "64x":
		b, err := hex.DecodeString(value)
		if err != nil {
			l.add(path, n, "bad hexadecimal value")
			return
		}
		if tag == "64x" {
			value = netip.AddrFrom4([4]byte(pad4(b))).String()
			break
		}
		if len(b) == 6 && !printable(b) && !allowedMAC(b) {
			l.add(path, n, "MAC %s is neither a documentation nor a locally administered address", net.HardwareAddr(b))
		}
		value = string(b)
	}
	for _, msg := range checkText(value) {
		l.add(path, n, "%s", msg)
	}
	for _, msg := range checkSecrets(value) {
		l.add(path, n, "%s", msg)
	}
}

func pad4(b []byte) []byte {
	out := make([]byte, 4)
	copy(out, b)
	return out
}

func printable(b []byte) bool {
	return !slices.ContainsFunc(b, func(c byte) bool { return c < 0x20 || c > 0x7e })
}

var documentation = []netip.Prefix{
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("2001:db8::/32"),
}

// allowedIP accepts documentation addresses, the unspecified address and
// network masks, as the simulator loader does.
func allowedIP(a netip.Addr) bool {
	a = a.Unmap()
	if slices.ContainsFunc(documentation, func(p netip.Prefix) bool { return p.Contains(a) }) || a.IsUnspecified() {
		return true
	}
	if !a.Is4() {
		return false
	}
	b := a.As4()
	ones, bits := net.IPv4Mask(b[0], b[1], b[2], b[3]).Size()
	return bits == 32 && ones > 0
}

// allowedMAC accepts the RFC 7042 documentation range, locally administered
// addresses and the all-zero address.
func allowedMAC(m []byte) bool {
	return bytes.HasPrefix(m, []byte{0x00, 0x00, 0x5e, 0x00, 0x53}) || m[0]&0x02 != 0 ||
		bytes.Equal(m, make([]byte, len(m)))
}

var (
	dottedPattern = regexp.MustCompile(`\d+(?:\.\d+)+`)
	colonPattern  = regexp.MustCompile(`[0-9A-Fa-f]*(?:[:-][0-9A-Fa-f]*){2,}`)
	// Cisco notation, aaaa.bbbb.cccc.
	ciscoMAC = regexp.MustCompile(`\b[0-9A-Fa-f]{4}\.[0-9A-Fa-f]{4}\.[0-9A-Fa-f]{4}\b`)
	hostname = regexp.MustCompile(`(?i)\b(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+([a-z]{2,63})\b`)
)

// Top-level domains that mark a host name as real. Two-letter labels that
// are also common words or file and field names (id, in, is, it, at, no, to,
// me, so, do, be, md) are left out to avoid false findings.
var realTLDs = map[string]bool{}

func init() {
	for _, t := range strings.Fields(`com net org edu gov mil int info biz name pro mobi aero coop
		io co ai app dev cloud online site tech xyz top shop store blog page link club
		us uk de fr nl ru cn jp kr tw hk sg vn au nz ca br mx ar cl es pt pl cz sk hu ro bg gr
		tr il ir in sa ae eg za ng ke ch li lu se dk fi ee lv lt ua by kz th my ph pk bd lk
		su eu asia tv cc ws fm gg je im`) {
		realTLDs[t] = true
	}
	// Words above that are too common to be domains are dropped again.
	for _, t := range []string{"in", "my"} {
		delete(realTLDs, t)
	}
}

// exampleDomain accepts the names reserved for documentation and testing
// (RFC 2606, RFC 6761).
func exampleDomain(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, d := range []string{"example.com", "example.net", "example.org"} {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	for _, tld := range []string{".example", ".test", ".invalid", ".localhost"} {
		if strings.HasSuffix(host, tld) {
			return true
		}
	}
	return false
}

// checkText reports addresses, MACs and host names that are not synthetic.
func checkText(s string) []string {
	var out []string
	for _, m := range dottedPattern.FindAllString(s, -1) {
		if a, err := netip.ParseAddr(m); err == nil && !allowedIP(a) {
			out = append(out, fmt.Sprintf("address %s is not in a documentation range", m))
		}
	}
	for _, m := range colonPattern.FindAllString(s, -1) {
		if mac, err := net.ParseMAC(m); err == nil {
			if !allowedMAC(mac) {
				out = append(out, fmt.Sprintf("MAC %s is neither a documentation nor a locally administered address", m))
			}
		} else if a, err := netip.ParseAddr(m); err == nil && !allowedIP(a) {
			out = append(out, fmt.Sprintf("address %s is not in a documentation range", m))
		}
	}
	for _, m := range ciscoMAC.FindAllString(s, -1) {
		if mac, err := net.ParseMAC(m); err == nil && !allowedMAC(mac) {
			out = append(out, fmt.Sprintf("MAC %s is neither a documentation nor a locally administered address", m))
		}
	}
	for _, m := range hostname.FindAllStringSubmatch(s, -1) {
		if realTLDs[strings.ToLower(m[1])] && !exampleDomain(m[0]) {
			out = append(out, fmt.Sprintf("host name %s is not in an example domain (example.com, example.net, example.org, .example, .test, .invalid)", m[0]))
		}
	}
	return out
}

var (
	secretKey = regexp.MustCompile(`(?i)(password|passwd|passphrase|secret|community|api[_-]?key|token|auth[_-]?key|priv[_-]?key|private[_-]?key)["']?\s*[:=]\s*["']?([^"',}\s]+)`)
	// Well-known secret formats.
	secretFormats = []struct {
		name string
		re   *regexp.Regexp
	}{
		{"a private key", regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`)},
		{"an AWS access key", regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`)},
		{"a GitHub token", regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{36}|github_pat_[A-Za-z0-9_]{22,})\b`)},
		{"a Slack token", regexp.MustCompile(`\bxox[abposr]-[A-Za-z0-9-]{10,}\b`)},
		{"a JSON web token", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.`)},
	}
	// Factory defaults that are real credentials on real devices.
	defaultCredentials = map[string]bool{"public": true, "private": true, "admin": true, "cisco": true, "password": true}
)

// checkSecrets reports values that look like real credentials. Test values
// must say so: they contain "test" (or are a placeholder such as "<redacted>").
func checkSecrets(s string) []string {
	var out []string
	for _, f := range secretFormats {
		if f.re.MatchString(s) {
			out = append(out, "looks like "+f.name)
		}
	}
	for _, m := range secretKey.FindAllStringSubmatch(s, -1) {
		v := strings.ToLower(m[2])
		if strings.Contains(v, "test") || strings.HasPrefix(v, "<") || strings.HasPrefix(v, "$") || v == "null" {
			continue
		}
		if defaultCredentials[v] || len(v) >= 6 {
			out = append(out, fmt.Sprintf("value of %q looks like a real credential: test values must contain \"test\"", m[1]))
		}
	}
	return out
}

// Tables whose indexes hold addresses (RFC 4293, RFC 4188, RFC 4363,
// IEEE 802.1AB).
type indexKind int

const (
	ipv4Index indexKind = iota // four arcs
	inetIndex                  // InetAddressType, length, octets
	macIndex                   // six arcs
	atIndex                    // NetworkAddress: tag 1 and four arcs, or four arcs
)

var indexed = []struct {
	prefix string
	skip   int // arcs between the prefix and the address (column included)
	kind   indexKind
}{
	{"1.3.6.1.2.1.3.1.1.", 2, atIndex},             // atTable: column, ifIndex
	{"1.3.6.1.2.1.4.20.1.", 1, ipv4Index},          // ipAddrTable
	{"1.3.6.1.2.1.4.21.1.", 1, ipv4Index},          // ipRouteTable
	{"1.3.6.1.2.1.4.22.1.", 2, ipv4Index},          // ipNetToMediaTable: column, ifIndex
	{"1.3.6.1.2.1.4.34.1.", 1, inetIndex},          // ipAddressTable
	{"1.3.6.1.2.1.4.35.1.", 2, inetIndex},          // ipNetToPhysicalTable: column, ifIndex
	{"1.3.6.1.2.1.17.4.3.1.", 1, macIndex},         // dot1dTpFdbTable
	{"1.3.6.1.2.1.17.7.1.2.2.1.", 2, macIndex},     // dot1qTpFdbTable: column, fdbId
	{"1.0.8802.1.1.2.1.3.8.1.", 1, inetIndex},      // lldpLocManAddrTable
	{"1.0.8802.1.1.2.1.4.2.1.", 4, inetIndex},      // lldpRemManAddrTable: column, time mark, port, index
	{"1.3.111.2.802.1.1.4.1.4.2.1.", 5, inetIndex}, // lldpV2RemManAddrTable
}

// checkIndex decodes addresses and MACs in the index of known tables.
func checkIndex(oid string) []string {
	for _, t := range indexed {
		rest, ok := strings.CutPrefix(oid, t.prefix)
		if !ok {
			continue
		}
		var arcs []byte
		for _, s := range strings.Split(rest, ".") {
			n, err := strconv.ParseUint(s, 10, 32)
			if err != nil {
				return []string{"bad OID " + oid}
			}
			arcs = append(arcs, byte(min(n, 256)))
			if n > 255 && len(arcs) > t.skip {
				return []string{fmt.Sprintf("OID %s: index arc %d is not an octet", oid, n)}
			}
		}
		if len(arcs) <= t.skip {
			return nil
		}
		idx := arcs[t.skip:]
		switch t.kind {
		case ipv4Index:
			if len(idx) >= 4 {
				if a := netip.AddrFrom4([4]byte(idx[:4])); !allowedIP(a) {
					return []string{fmt.Sprintf("OID %s: index address %s is not in a documentation range", oid, a)}
				}
			}
		case atIndex:
			// RFC 1213 encodes the NetworkAddress choice with its tag 1 before
			// the address; some agents leave the tag out.
			if len(idx) == 5 && idx[0] == 1 {
				idx = idx[1:]
			}
			if len(idx) == 4 {
				if a := netip.AddrFrom4([4]byte(idx)); !allowedIP(a) {
					return []string{fmt.Sprintf("OID %s: index address %s is not in a documentation range", oid, a)}
				}
			}
		case macIndex:
			if len(idx) >= 6 && !allowedMAC(idx[:6]) {
				return []string{fmt.Sprintf("OID %s: index MAC %s is neither a documentation nor a locally administered address", oid, net.HardwareAddr(idx[:6]))}
			}
		case inetIndex:
			if len(idx) >= 2 && (idx[0] == 1 || idx[0] == 2) && len(idx) >= 2+int(idx[1]) {
				if a, ok := netip.AddrFromSlice(idx[2 : 2+int(idx[1])]); ok && !allowedIP(a) {
					return []string{fmt.Sprintf("OID %s: index address %s is not in a documentation range", oid, a)}
				}
			}
		}
		return nil
	}
	return nil
}
