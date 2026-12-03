package redact_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/anhtn1980/opennetmanager/internal/logging"
	"github.com/anhtn1980/opennetmanager/internal/redact"
	"github.com/anhtn1980/opennetmanager/test/canary"
)

// Secret field names of the contracts. TestContractSecretFields fails when a
// contract marks a field that is missing here.
var (
	// SPEC-001: vault_entry JSON, hash columns, snmp_trap and the contents of
	// notification and MFA vault entries.
	spec001Fields = []string{
		"auth_pass", "priv_pass", "password_hash", "token_hash",
		"community_or_user", "smtp_password", "bot_token",
		"webhook_hmac_secret", "totp_secret",
	}
	// api/openapi.yaml: writeOnly and x-onm-secret-once properties.
	openAPIFields = []string{
		"auth_passphrase", "community", "current_password", "new_password",
		"passphrase", "password", "priv_passphrase", "private_key", "secret",
		"setup_token", "token",
	}
	// proto/onm/plugin/v1: fields marked (sensitive) = true, and the
	// per-launch session token metadata header.
	protoFields = []string{
		"auth_passphrase", "community", "enable_secret", "passphrase",
		"password", "priv_passphrase", "private_key_pem", "token",
		"onm-session-token",
	}
)

// camel returns the protojson spelling of a snake_case name.
func camel(s string) string {
	parts := strings.Split(s, "_")
	for i := 1; i < len(parts); i++ {
		parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
	}
	return strings.Join(parts, "")
}

func TestSecretFieldNames(t *testing.T) {
	names := slices.Concat(spec001Fields, openAPIFields, protoFields,
		[]string{"authPass", "privPass", "auth-pass", "priv.pass", "AUTH_PASS"})
	for _, name := range slices.Clone(names) {
		names = append(names, camel(name))
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			if !redact.IsSensitiveKey(name) {
				t.Fatalf("%q is not a sensitive key", name)
			}
			c := canary.NewSet()
			doc, err := json.Marshal(map[string]any{name: c.Secret("json")})
			if err != nil {
				t.Fatal(err)
			}
			out, err := redact.RedactJSON(doc)
			if err != nil {
				t.Fatal(err)
			}
			c.AssertClean(t, "RedactJSON", out)

			var buf bytes.Buffer
			logging.New(&buf, logging.Options{}).Info("field", name, c.Secret("attr"),
				"object", map[string]string{name: c.Secret("map")})
			c.AssertClean(t, "log", buf.Bytes())

			for _, text := range []string{
				name + "=" + c.Secret("equals"),
				"failed: " + name + ": " + c.Secret("colon"),
				name + `:"` + c.Secret("textproto") + `"`,
				string(doc),
				`{\"` + name + `\":\"` + c.Secret("escaped") + `\"}`,
			} {
				c.AssertClean(t, "String", []byte(redact.String(text)))
			}
		})
	}
}

// SNMPv3 passphrases may contain spaces.
func TestSpacedPassphraseInText(t *testing.T) {
	for _, key := range []string{"auth_pass", "priv_pass", "authPass", "priv-pass", "auth_passphrase"} {
		c := canary.NewSet()
		out := redact.String(key + "=correct horse " + c.Secret(key))
		c.AssertClean(t, key, []byte(out))
		if strings.Contains(out, "horse") {
			t.Errorf("partly redacted: %q", out)
		}
	}
}

func read(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.FromSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
}

func TestContractSecretFields(t *testing.T) {
	check := func(source string, found, listed []string) {
		t.Helper()
		if len(found) == 0 {
			t.Fatalf("%s: no secret fields found; the scan is broken", source)
		}
		for _, f := range found {
			if !slices.Contains(listed, f) || !redact.IsSensitiveKey(f) {
				t.Errorf("%s: secret field %q is not listed or not redacted", source, f)
			}
		}
		// Every listed contract name must still be found, so the scan cannot
		// silently stop matching. Metadata headers are not marked fields.
		for _, l := range listed {
			if l != "onm-session-token" && !slices.Contains(found, l) {
				t.Errorf("%s: listed field %q was not found", source, l)
			}
		}
	}

	var proto []string
	marked := 0
	field := regexp.MustCompile(`^\s*(?:(?:repeated|optional)\s+)?[\w.]+\s+(\w+)\s*=\s*\d+\s*\[.*\(sensitive\)\s*=\s*true`)
	files, err := filepath.Glob("../../proto/onm/plugin/v1/*.proto")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		for _, line := range read(t, f) {
			if strings.Contains(line, "(sensitive) = true") && !strings.HasPrefix(strings.TrimSpace(line), "//") {
				marked++
			}
			if m := field.FindStringSubmatch(line); m != nil {
				proto = append(proto, m[1])
			}
		}
	}
	if len(proto) != marked {
		t.Errorf("proto: parsed %d of %d sensitive fields", len(proto), marked)
	}
	check("proto", proto, protoFields)

	var api []string
	lines := read(t, "../../api/openapi.yaml")
	marker := regexp.MustCompile(`(?:writeOnly|x-onm-secret-once): true`)
	inline := regexp.MustCompile(`^\s*(\w+): \{`)
	parent := regexp.MustCompile(`^\s*(\w+):\s*$`)
	indent := func(s string) int { return len(s) - len(strings.TrimLeft(s, " ")) }
	for i, line := range lines {
		if !marker.MatchString(line) {
			continue
		}
		if m := inline.FindStringSubmatch(line); m != nil {
			api = append(api, m[1])
			continue
		}
		for j := i - 1; j >= 0; j-- {
			if strings.TrimSpace(lines[j]) != "" && indent(lines[j]) < indent(line) {
				m := parent.FindStringSubmatch(lines[j])
				if m == nil {
					t.Fatalf("openapi.yaml:%d: cannot name the marked property", i+1)
				}
				// A whole schema, not a property: its users are properties
				// named "secret".
				if m[1] == "CredentialSecretInput" {
					m[1] = "secret"
				}
				api = append(api, m[1])
				break
			}
		}
	}
	check("openapi", api, openAPIFields)
}
