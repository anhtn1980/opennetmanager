package redact_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/anhtn1980/opennetmanager/internal/redact"
	"github.com/anhtn1980/opennetmanager/test/canary"
)

// clean redacts the text built around two fresh secrets, with delimiter
// characters between them, and checks that neither survives.
func clean(t *testing.T, format, between string) {
	t.Helper()
	c := canary.NewSet()
	in := fmt.Sprintf(format, c.Secret("head")+between+c.Secret("tail"))
	out := redact.String(in)
	c.AssertClean(t, fmt.Sprintf("format %q, between %q", format, between), []byte(out))
	if again := redact.String(out); again != out {
		t.Errorf("not idempotent: %q -> %q", out, again)
	}
}

func TestURLPasswordDelimiters(t *testing.T) {
	for _, between := range []string{"/", "+x=/", " ", "'", `"`, "@", ":", "?", "#", "&", "://", "[", "]"} {
		for _, format := range []string{
			"postgres://onm:%s@db:5432/onm?sslmode=require",
			"postgres://onm:%s@db/onm",
			`parse "postgres://u:%s@h/db": bad port`,
			"redis://:%s@db.example.net",
			"postgres://u:%s@[2001:db8::1]:5432/onm",
		} {
			clean(t, format, between)
		}
	}
	for _, in := range []string{"https://example.net:8443/path", "http://[2001:db8::1]:80/ mail bob@example.net"} {
		if out := redact.String(in); out != in {
			t.Errorf("String(%q) = %q", in, out)
		}
	}
}

func TestValueDelimiters(t *testing.T) {
	clean(t, "host=db password=%s user=x", "&")
	clean(t, "host=db password=&%s user=x", "")
	clean(t, `host=db password='%s' user=x`, `\' `)
	clean(t, "GET /x?password=%s&page=1", "")
	// JSON nested in a string, with a quote and a backslash inside the value.
	clean(t, `{\"password\":\"%s\"}`, `\\\"`)
	clean(t, `{\\\"password\\\":\\\"%s\\\"}`, `\\\\\\\"`)
	clean(t, `{"password":"%s"}`, `\\\"`)
	// A value that merely starts with the placeholder is not "already done".
	clean(t, "Cookie: onm_ABCDEFGHIJKLMNOPQRSTUVWX1; sid=%s", "")
	clean(t, "passphrase=[REDACTED] %s", "")
	clean(t, "token=[REDACTED]%s", "")

	for in, want := range map[string]string{
		`{\"password\":\"x\\\\\",\"user\":\"u\"}`: `{\"password\":\"[REDACTED]\",\"user\":\"u\"}`,
		`{"password":"x\\","user":"u"}`:           `{"password":"[REDACTED]","user":"u"}`,
		"?token=x&page=1":                         "?token=[REDACTED]&page=1",
		"a=1&token=x&page=1":                      "a=1&token=[REDACTED]&page=1",
	} {
		if out := redact.String(in); out != want {
			t.Errorf("String(%q) = %q, want %q", in, out, want)
		}
	}
}

func TestMoreSecretNames(t *testing.T) {
	for _, key := range []string{"pass", "smtp_pass", "db_pass", "ssh_pass", "SshPass", "SSHPass", "dbpass",
		"enable-pass", "hmac_key", "HmacKey", "signing_key", "pre-shared-key", "pre_shared_key", "PreSharedKey"} {
		if !redact.IsSensitiveKey(key) {
			t.Errorf("%q must be sensitive", key)
		}
		clean(t, key+"=%s", "")
		clean(t, "failed: "+key+": %s", "")
	}
	for _, key := range []string{"bypass", "passed", "compass_heading", "mfa_passed"} {
		if redact.IsSensitiveKey(key) {
			t.Errorf("%q must not be sensitive", key)
		}
	}
}

func TestQuotedCommunity(t *testing.T) {
	clean(t, `invalid community "%s"`, " ")
	clean(t, `community string '%s' rejected`, " ")
	clean(t, `unterminated community "%s`, " ")
	if out := redact.String(`bad community "x" on port 1`); out != `bad community "[REDACTED]" on port 1` {
		t.Errorf("got %q", out)
	}
}

// The first match of a whole-line key must consume the line, so that later
// keys on it are not each rescanned to its end (which was quadratic). Checked
// on the output: timing bounds are unreliable under the race detector.
func TestRepeatedKeysOnOneLine(t *testing.T) {
	for _, key := range []string{"passphrase=", "cookie: "} {
		in := strings.Repeat(key+"[REDACTED] ", 1000) + "\nnext line"
		if out, want := redact.String(in), key+"[REDACTED]\nnext line"; out != want {
			t.Errorf("%q: got %d bytes %.60q", key, len(out), out)
		}
	}
}
