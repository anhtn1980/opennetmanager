package fixture

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	schemaPath = "../../../schemas/simulator-fixture.schema.json"
	baseline   = "../testdata"
)

func schema(t *testing.T) *Schema {
	t.Helper()
	s, err := LoadSchema(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestBaselineFixtures(t *testing.T) {
	fixtures, err := schema(t).LoadAll(baseline)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	values := map[string]string{}
	for _, f := range fixtures {
		ids = append(ids, f.Spec.ID+"@"+f.Address.String())
		for _, r := range f.Records {
			if r.Tag != "4" && r.Tag != "4x" {
				continue
			}
			b, err := r.Bytes()
			if err != nil {
				t.Fatal(err)
			}
			values[f.Spec.ID] += string(b) + "\x00"
		}
	}
	if got, want := strings.Join(ids, " "), "l2-switch@192.0.2.10 router@198.51.100.1 ap-hostile@203.0.113.20"; got != want {
		t.Errorf("fixtures = %s, want %s", got, want)
	}
	// SEC-020 tests need these device-sourced strings.
	for _, hostile := range []string{"<script>", "\r\n", "\x00=cmd|"} {
		if !strings.Contains(values["ap-hostile"], hostile) {
			t.Errorf("ap-hostile has no string with %q", hostile)
		}
	}
}

const descriptor = `fixture_version: 1
id: unit-device
device: { vendor: "Example", model: "EX", sys_object_id: "1.3.6.1.4.1.32473.1.9" }
address: 192.0.2.99
endpoints:
  snmp:
    data: snmp/device.snmprec
    v2c_communities: ["test-community"]
    v3_users:
      - { username: "test-user", security_level: auth_priv, auth_protocol: sha256,
          auth_passphrase: "test-auth-pass", priv_protocol: aes128, priv_passphrase: "test-priv-pass" }
expected:
  inventory.read: { file: expected/inventory.read.json }
sanitization: { synthetic: true }
`

const records = "1.3.6.1.2.1.1.1.0|4|Synthetic device\n" +
	"1.3.6.1.2.1.1.5.0|4|unit.example.net\n"

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadAccepts(t *testing.T) {
	for name, data := range map[string]string{
		"plain":                records,
		"CRLF checkout":        strings.ReplaceAll(records, "\n", "\r\n"),
		"documentation values": records + "1.3.6.1.2.1.2.2.1.6.1|4x|00005e005301\n1.3.6.1.2.1.4.20.1.1.192.0.2.99|64|192.0.2.99\n1.3.6.1.2.1.4.20.1.3.192.0.2.99|64x|ffffff00\n1.3.6.1.2.1.31.1.1.1.18.1|4|to 2001:db8::1 and 02:00:00:aa:bb:cc at 12:30:45\n",
	} {
		dir := t.TempDir()
		write(t, dir, "fixture.yaml", descriptor)
		write(t, dir, "snmp/device.snmprec", data)
		if _, err := schema(t).Load(dir); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLoadRefuses(t *testing.T) {
	edit := func(old, new string) string {
		if !strings.Contains(descriptor, old) {
			t.Fatalf("descriptor has no %q", old)
		}
		return strings.Replace(descriptor, old, new, 1)
	}
	line := func(s string) string { return records + s + "\n" }
	// Addresses outside the documentation ranges are assembled here so that no
	// file of the repository holds one as a literal.
	private := strings.Join([]string{"10", "1", "2", "3"}, ".")
	vendorMAC := strings.Join([]string{"00", "1b", "2c", "3d", "4e", "5f"}, ":")
	cases := []struct {
		name, descriptor, records, want string
	}{
		{"private address", edit("192.0.2.99", private), records, "schema"},
		{"IPv6 management address", edit("192.0.2.99", `"2001:db8::1"`), records, "IPv4 only"},
		{"impossible address", edit("192.0.2.99", "192.0.2.999"), records, "address"},
		{"reserved host octet", edit("192.0.2.99", "192.0.2.254"), records, "last octet"},
		{"not synthetic", edit("synthetic: true", "synthetic: false"), records, "schema"},
		{"no sanitization", edit("sanitization: { synthetic: true }", ""), records, "schema"},
		{"unknown property", descriptor + "owner: someone\n", records, "schema"},
		{"second document", descriptor + "---\na: 1\n", records, "more than one"},
		{"real vendor", edit("1.3.6.1.4.1.32473.1.9", "1.3.6.1.4.1.9.1.1"), records, "enterprise OID"},
		{"production community", edit("test-community", "public"), records, "test-only"},
		{"argument injection", edit("test-community", "--test"), records, "test-only"},
		{"real passphrase", edit("test-auth-pass", strings.Repeat("z", 12)), records, "test-only"},
		{"short passphrase", edit("test-priv-pass", "test"), records, "test-only"},
		{"level mismatch", edit("auth_priv", "auth_no_priv"), records, "security_level"},
		{"no SNMP endpoint", edit("  snmp:\n    data: snmp/device.snmprec", "  http:\n    routes: http/routes.yaml\n  x:\n    data: x"), records, "schema"},
		{"missing data file", edit("snmp/device.snmprec", "snmp/other.snmprec"), records, "does not exist"},
		{"address in description", descriptor + "description: copied from " + private + "\n", records, "documentation range"},
		{"address in a string", descriptor, line("1.3.6.1.2.1.31.1.1.1.18.1|4|to " + private), "documentation range"},
		{"address in hex string", descriptor, line("1.3.6.1.2.1.31.1.1.1.18.1|4x|31302e312e322e33"), "documentation range"},
		{"IpAddress value", descriptor, line("1.3.6.1.2.1.4.20.1.1.1|64|" + private), "documentation range"},
		{"IpAddress hex value", descriptor, line("1.3.6.1.2.1.4.20.1.1.1|64x|0a010203"), "documentation range"},
		{"vendor MAC", descriptor, line("1.3.6.1.2.1.2.2.1.6.1|4x|001b2c3d4e5f"), "MAC"},
		{"vendor MAC in text", descriptor, line("1.3.6.1.2.1.31.1.1.1.18.1|4|" + vendorMAC), "MAC"},
		{"vendor OID value", descriptor, line("1.3.6.1.2.1.31.1.1.1.18.1|6|1.3.6.1.4.1.9"), "enterprise OID"},
		{"variation module", descriptor, line("1.3.6.1.2.1.31.1.1.1.18.1|4:subprocess|x"), "not supported"},
		{"escaped value", descriptor, line("1.3.6.1.2.1.31.1.1.1.18.1|4e|x"), "not supported"},
		{"opaque value", descriptor, line("1.3.6.1.2.1.31.1.1.1.18.1|68x|001b2c3d4e5f"), "not supported"},
		{"text as integer", descriptor, line("1.3.6.1.2.1.31.1.1.1.18.1|2|" + private), "integer"},
		{"text as counter", descriptor, line("1.3.6.1.2.1.31.1.1.1.18.1|65|" + vendorMAC), "integer"},
		{"text as Counter64", descriptor, line("1.3.6.1.2.1.31.1.1.1.18.1|70|x"), "integer"},
		{"text as Null", descriptor, line("1.3.6.1.2.1.31.1.1.1.18.1|5|" + private), "Null"},
		{"unordered", descriptor, line("1.3.6.1.2.1.1.3.0|67|1"), "ascending"},
		{"duplicate OID", descriptor, line("1.3.6.1.2.1.1.5.0|4|again"), "ascending"},
		{"blank line", descriptor, line(""), "OID|TAG|VALUE"},
	}
	s := schema(t)
	for _, tc := range cases {
		dir := t.TempDir()
		write(t, dir, "fixture.yaml", tc.descriptor)
		write(t, dir, "snmp/device.snmprec", tc.records)
		if _, err := s.Load(dir); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error = %v, want one containing %q", tc.name, err, tc.want)
		}
	}
}

func TestLoadScansEveryFile(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "fixture.yaml", descriptor)
	write(t, dir, "snmp/device.snmprec", records)
	write(t, dir, "expected/inventory.read.json", `["`+strings.Join([]string{"172", "16", "0", "1"}, ".")+`"]`)
	if _, err := schema(t).Load(dir); err == nil || !strings.Contains(err.Error(), "documentation range") {
		t.Errorf("error = %v", err)
	}
}

func TestCredentialIsNotEchoed(t *testing.T) {
	dir := t.TempDir()
	value := strings.Repeat("Z", 12)
	write(t, dir, "fixture.yaml", strings.Replace(descriptor, "test-auth-pass", value, 1))
	write(t, dir, "snmp/device.snmprec", records)
	if _, err := schema(t).Load(dir); err == nil || strings.Contains(err.Error(), value) {
		t.Errorf("error = %v: want a refusal that does not repeat the value", err)
	}
}

func TestLoadRefusesOtherEndpoints(t *testing.T) {
	// Assembled at run time, like every refused credential in these tests.
	value := strings.Repeat("Z", 12)
	for name, endpoint := range map[string]string{
		"ssh":             "  ssh: { session: ssh/session.yaml, username: " + value + ", password: " + value + " }\n",
		"http":            "  http: { routes: http/routes.yaml, token: " + value + " }\n",
		"ssh, test value": "  ssh: { session: ssh/session.yaml, password: test-ssh-pass }\n",
	} {
		dir := t.TempDir()
		write(t, dir, "fixture.yaml", strings.Replace(descriptor, "endpoints:\n", "endpoints:\n"+endpoint, 1))
		write(t, dir, "snmp/device.snmprec", records)
		_, err := schema(t).Load(dir)
		if err == nil || !strings.Contains(err.Error(), "not supported before M4") || strings.Contains(err.Error(), value) {
			t.Errorf("%s: error = %v", name, err)
		}
	}
}

func TestSchemaFailureHidesValues(t *testing.T) {
	value := "test-" + strings.Repeat("q", 12)
	base := strings.Replace(descriptor, "test-auth-pass", value, 1)
	for name, tc := range map[string]struct{ descriptor, want string }{
		"unknown property": {base + "owner: someone\n", `at "/": "additionalProperties"`},
		"unknown in user": {strings.Replace(base, "priv_protocol: aes128", "priv_protocol: aes128, note: x", 1),
			`at "/endpoints/snmp/v3_users/0": "additionalProperties"`},
		"wrong type": {strings.Replace(base, `v2c_communities: ["test-community"]`, "v2c_communities: "+value, 1),
			`at "/endpoints/snmp/v2c_communities": "type"`},
		"value not in enum": {strings.Replace(base, "auth_protocol: sha256", "auth_protocol: "+value, 1),
			`at "/endpoints/snmp/v3_users/0/auth_protocol": "enum"`},
	} {
		dir := t.TempDir()
		write(t, dir, "fixture.yaml", tc.descriptor)
		write(t, dir, "snmp/device.snmprec", records)
		_, err := schema(t).Load(dir)
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), value) {
			t.Errorf("%s: error = %v, want %q and no value", name, err, tc.want)
		}
	}
}

func TestLoadAllRefusesDuplicates(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"one", "two"} {
		write(t, root, name+"/fixture.yaml", strings.Replace(descriptor, "unit-device", "unit-"+name, 1))
		write(t, root, name+"/snmp/device.snmprec", records)
	}
	if _, err := schema(t).LoadAll(root); err == nil || !strings.Contains(err.Error(), "already used") {
		t.Errorf("error = %v", err)
	}
	if _, err := schema(t).LoadAll(t.TempDir()); err == nil {
		t.Error("an empty directory was accepted")
	}
}
