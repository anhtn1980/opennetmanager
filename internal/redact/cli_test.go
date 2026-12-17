package redact

import (
	"strings"
	"testing"
)

func TestCLI(t *testing.T) {
	// Built at run time, so that no literal in the history looks like a secret.
	word := strings.Join([]string{"Amber", "Kestrel", "Orchard", "41"}, "-")
	hex := "0x" + strings.Repeat("9f3a", 8)
	phrase := strings.Join([]string{"alpha", "beta", "gamma"}, " ")
	for _, in := range []string{
		"snmpwalk -v2c -c " + word + " 10.0.0.1",
		"snmpget -v3 -u ops -A" + word + " 10.0.0.1",
		"snmpbulkwalk -v3 -l authPriv -u ops -a SHA -A " + word + " -x AES -X " + word + " 10.0.0.1",
		"snmpwalk -v3 -u ops -3m " + hex + " 10.0.0.1",
		"snmpwalk -v3 -u ops -3M " + hex + " -3K " + hex + " 10.0.0.1",
		"snmpwalk -v3 -u ops -3k" + hex + " 10.0.0.1",
		"snmpwalk -v3 -u ops -A '" + phrase + "' 10.0.0.1",
		`snmpwalk -v3 -u ops -X "` + phrase + `" 10.0.0.1`,
		"snmpwalk -v3 -u ops -A '" + phrase,
		"snmp-server community " + word + " RO",
		"enable secret 5 " + word,
		"username ops privilege 15 password 7 " + word,
		"snmp-server user ops g1 v3 auth sha " + word + " priv aes 128 " + word,
		"key-string '" + phrase + "'",
	} {
		got := CLI(in)
		for _, secret := range []string{word, hex, "beta", "gamma"} {
			if strings.Contains(got, secret) {
				t.Errorf("CLI(%q) = %q keeps %q", in, got, secret)
			}
		}
		if !strings.Contains(got, Placeholder) {
			t.Errorf("CLI(%q) = %q has no placeholder", in, got)
		}
	}
	for in, want := range map[string]string{
		"snmpwalk -v3 -u ops -a SHA -x AES -l authPriv 10.0.0.1": "snmpwalk -v3 -u ops -a SHA -x AES -l authPriv 10.0.0.1",
		"snmpwalk 10.0.0.1: timeout after 3 retries":             "snmpwalk 10.0.0.1: timeout after 3 retries",
		"snmp-server community [REDACTED] RO":                    "snmp-server community [REDACTED] RO",
		"snmpwalk -v3 -A '" + phrase + "' -l authPriv 10.0.0.1":  "snmpwalk -v3 -A [REDACTED] -l authPriv 10.0.0.1",
		// -c outside an SNMP tool's line is not an SNMP flag.
		"curl -c cookies.txt https://example.net/": "curl -c cookies.txt https://example.net/",
	} {
		if got := CLI(in); got != want {
			t.Errorf("CLI(%q) = %q, want %q", in, got, want)
		}
	}
}
