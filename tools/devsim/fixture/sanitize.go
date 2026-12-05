package fixture

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Sanitisation rules of SPEC-003 section 3.16.

var (
	documentation = []netip.Prefix{
		netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.0/24"),
		netip.MustParsePrefix("2001:db8::/32"),
	}

	// Whole dotted numbers: only those with four parts can be addresses, so
	// longer OIDs do not match.
	dottedPattern = regexp.MustCompile(`\d+(?:\.\d+)+`)
	// Candidates for IPv6 and MAC addresses; netip and net decide what they are.
	colonPattern = regexp.MustCompile(`[0-9A-Fa-f]*(?:[:-][0-9A-Fa-f]*){2,}`)
)

// MaxHostOctet is the highest last octet a fixture may use. Above it each
// simulator network keeps addresses for itself and for attached test clients.
const MaxHostOctet = 223

// checkAddress accepts a management address the simulator can serve.
func checkAddress(s string) (netip.Addr, error) {
	a, err := netip.ParseAddr(s)
	if err != nil {
		return a, fmt.Errorf("address: %w", err)
	}
	if !isDocumentation(a) {
		return a, fmt.Errorf("address %s is not in a documentation range", a)
	}
	if !a.Is4() {
		return a, fmt.Errorf("address %s: the simulator serves IPv4 only", a)
	}
	if last := a.As4()[3]; last == 0 || last > MaxHostOctet {
		return a, fmt.Errorf("address %s: the last octet must be 1 to %d", a, MaxHostOctet)
	}
	return a, nil
}

func isDocumentation(a netip.Addr) bool {
	return slices.ContainsFunc(documentation, func(p netip.Prefix) bool { return p.Contains(a) })
}

// allowedIP accepts documentation addresses, the unspecified address and
// network masks.
func allowedIP(a netip.Addr) bool {
	if isDocumentation(a) || a.IsUnspecified() {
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

// checkText refuses addresses outside the allowed ranges in free text.
func checkText(s string) error {
	for _, m := range dottedPattern.FindAllString(s, -1) {
		a, err := netip.ParseAddr(m)
		if err == nil && !allowedIP(a) {
			return fmt.Errorf("address %s is not in a documentation range", m)
		}
	}
	for _, m := range colonPattern.FindAllString(s, -1) {
		if mac, err := net.ParseMAC(m); err == nil {
			if !allowedMAC(mac) {
				return fmt.Errorf("MAC %s is neither a documentation nor a locally administered address", m)
			}
		} else if a, err := netip.ParseAddr(m); err == nil && !allowedIP(a) {
			return fmt.Errorf("address %s is not in a documentation range", m)
		}
	}
	return nil
}

const (
	enterprises     = "1.3.6.1.4.1."
	exampleVendor   = "32473" // IANA example enterprise number
	exampleVendorID = enterprises + exampleVendor
)

// checkOID refuses OIDs of real vendors.
func checkOID(oid string) error {
	rest, ok := strings.CutPrefix(oid, enterprises)
	if ok && rest != exampleVendor && !strings.HasPrefix(rest, exampleVendor+".") {
		return fmt.Errorf("enterprise OID %s: invented vendors use %s", oid, exampleVendorID)
	}
	return nil
}

// Record is one line of a .snmprec file: OID|TAG|VALUE.
type Record struct {
	OID   string
	Tag   string // ASN.1 tag number, with suffix "x" when Value is hexadecimal
	Value string
}

// Bytes returns the octets of a string value.
func (r Record) Bytes() ([]byte, error) {
	if strings.HasSuffix(r.Tag, "x") {
		return hex.DecodeString(r.Value)
	}
	return []byte(r.Value), nil
}

// Tags the fixtures may use. Variation modules ("4:name") can run commands in
// the simulator; escaped values ("4e") and Opaque values ("68") hide content
// from sanitisation. None of them is accepted.
var tags = map[string]bool{
	"2": true, "4": true, "4x": true, "5": true, "6": true, "64": true,
	"64x": true, "65": true, "66": true, "67": true, "70": true,
}

var oidPattern = regexp.MustCompile(`^[0-2](\.(0|[1-9][0-9]{0,9}))+$`)

func parseRecords(data []byte) ([]Record, error) {
	if !utf8.Valid(data) {
		return nil, errors.New("not UTF-8: write binary values as hexadecimal (tag 4x)")
	}
	text := strings.TrimSuffix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	var out []Record
	var previous []uint64
	for i, line := range strings.Split(text, "\n") {
		fail := func(format string, args ...any) ([]Record, error) {
			return nil, fmt.Errorf("line %d: %s", i+1, fmt.Sprintf(format, args...))
		}
		parts := strings.SplitN(line, "|", 3)
		if len(parts) != 3 || !oidPattern.MatchString(parts[0]) || strings.Contains(line, "\r") {
			return fail("want OID|TAG|VALUE")
		}
		r := Record{OID: parts[0], Tag: parts[1], Value: parts[2]}
		if !tags[r.Tag] {
			return fail("tag %q is not supported", r.Tag)
		}
		// The simulator finds records by binary search.
		var arcs []uint64
		for _, s := range strings.Split(r.OID, ".") {
			n, err := strconv.ParseUint(s, 10, 32)
			if err != nil {
				return fail("OID arc %s is out of range", s)
			}
			arcs = append(arcs, n)
		}
		if slices.Compare(previous, arcs) >= 0 {
			return fail("OID %s is not in ascending order", r.OID)
		}
		previous = arcs
		if err := checkOID(r.OID); err != nil {
			return fail("%v", err)
		}
		if err := checkValue(r); err != nil {
			return fail("%v", err)
		}
		out = append(out, r)
	}
	return out, nil
}

func checkValue(r Record) error {
	switch r.Tag {
	case "6":
		return checkOID(r.Value)
	case "64", "64x":
		var a netip.Addr
		if r.Tag == "64" {
			a, _ = netip.ParseAddr(r.Value)
		} else if b, err := hex.DecodeString(r.Value); err == nil {
			a, _ = netip.AddrFromSlice(b)
		}
		if !a.Is4() || !allowedIP(a) {
			return fmt.Errorf("IpAddress %q is not in a documentation range", r.Value)
		}
	case "4", "4x":
		b, err := r.Bytes()
		if err != nil {
			return fmt.Errorf("bad hexadecimal value: %w", err)
		}
		// Six binary octets are what a MAC address looks like on the wire.
		if r.Tag == "4x" && len(b) == 6 && !printable(b) && !allowedMAC(b) {
			return fmt.Errorf("MAC %s is neither a documentation nor a locally administered address", net.HardwareAddr(b))
		}
		return checkText(string(b))
	// The remaining values must be what their tag says, so that no text escapes
	// the checks above.
	case "2":
		if _, err := strconv.ParseInt(r.Value, 10, 32); err != nil {
			return fmt.Errorf("value of tag %s is not a 32-bit integer", r.Tag)
		}
	case "65", "66", "67":
		if _, err := strconv.ParseUint(r.Value, 10, 32); err != nil {
			return fmt.Errorf("value of tag %s is not an unsigned 32-bit integer", r.Tag)
		}
	case "70":
		if _, err := strconv.ParseUint(r.Value, 10, 64); err != nil {
			return fmt.Errorf("value of tag %s is not an unsigned 64-bit integer", r.Tag)
		}
	case "5":
		if r.Value != "" {
			return errors.New("a Null value must be empty")
		}
	}
	return nil
}

func printable(b []byte) bool {
	return !slices.ContainsFunc(b, func(c byte) bool { return c < 0x20 || c > 0x7e })
}
