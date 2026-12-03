package redact_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/anhtn1980/opennetmanager/internal/redact"
	"github.com/anhtn1980/opennetmanager/test/canary"
)

func TestIsSensitiveKey(t *testing.T) {
	for _, k := range []string{"password", "Password", "new_password", "password_hash", "community",
		"authKey", "priv_key", "private_key", "token", "setup_token", "client_secret", "secret_id",
		"Authorization", "Set-Cookie", "X-Api-Key", "auth_passphrase", "master_key", "psk"} {
		if !redact.IsSensitiveKey(k) {
			t.Errorf("%q must be sensitive", k)
		}
	}
	for _, k := range []string{"username", "key_id", "token_id", "password_changed_at",
		"password_min_length", "secret_status", "correlation_id"} {
		if redact.IsSensitiveKey(k) {
			t.Errorf("%q must not be sensitive", k)
		}
	}
}

func TestStringPatterns(t *testing.T) {
	c := canary.NewSet()
	s := c.Secret("s")
	for _, in := range []string{
		"password=" + s,
		"dial: community: " + s + ", retrying",
		`{"authKey":"` + s + `"}`,
		`{\"privKey\":\"a \\ b ` + s + `\"}`,
		`token = 'with space ` + s + `'`,
		`password="a \" quote ` + s + `"`,
		`secret="unterminated ` + s,
		"GET /x?access_token=" + s + "&page=1",
		"map[password:" + s + "]",
		"{Password:" + s + " User:x}",
		"Authorization: Digest user=a, response=" + s,
		"Cookie: a=1; b=" + s,
		"passphrase: correct horse " + s,
		"got Bearer " + s,
		"postgres://onm_app:" + s + "@db.example.net:5432/onm",
		"key rejected: " + c.PrivateKeyPEM() + " end",
		strings.SplitAfter(c.PrivateKeyPEM(), "\nCANARY")[0][:28] + s,
		"bad token " + c.APIToken(),
		"__Host-onm_session=" + s,
	} {
		out := redact.String(in)
		c.AssertClean(t, fmt.Sprintf("String(%.20q...)", in), []byte(out))
		if !strings.Contains(out, redact.Placeholder) {
			t.Errorf("no placeholder in %q", out)
		}
		if again := redact.String(out); again != out {
			t.Errorf("not idempotent: %q -> %q", out, again)
		}
	}
}

func TestStringKeepsOrdinaryText(t *testing.T) {
	for _, in := range []string{
		"", "link down on port 3", "basic configuration loaded", "token_id=42 revoked",
		"onm_audit_chain_status onm_identity_decisions_total", "token prefix onm_AB12CD34",
		"internal/auth/token/token.go:42 +0x1d", "https://example.net:8443/path", "password: ",
	} {
		if out := redact.String(in); out != in {
			t.Errorf("String(%q) = %q", in, out)
		}
	}
}

type credential struct {
	User      string            `json:"user"`
	Community string            `json:"community"`
	Extra     map[string]string `json:"extra"`
}

type panicky struct{}

func (panicky) Error() string { panic("boom") }

func TestRedactValues(t *testing.T) {
	c := canary.NewSet()
	in := map[string]any{
		"password":             c.Secret("password"),
		"token":                map[string]any{"nested": c.Secret("nested")},
		"must_change_password": true,
		"list":                 []any{credential{"ops", c.Secret("community"), map[string]string{"authKey": c.Secret("authKey")}}},
		"headers":              http.Header{"Authorization": {c.Secret("authz")}, "Cookie": {c.Secret("cookie")}},
		"error":                fmt.Errorf("wrap: %w", errors.New("secret="+c.Secret("error"))),
		"raw":                  json.RawMessage(`{"privKey":"` + c.Secret("raw") + `"}`),
		"bytes":                []byte("setup_token=" + c.Secret("bytes")),
	}
	out, err := json.Marshal(redact.Redact(in))
	if err != nil {
		t.Fatal(err)
	}
	c.AssertClean(t, "Redact", out)
	for _, want := range []string{`"user":"ops"`, `"must_change_password":true`, "wrap: secret="} {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %s in %s", want, out)
		}
	}
	if in["password"] == redact.Placeholder {
		t.Error("input was modified")
	}
}

func TestRedactFailsClosed(t *testing.T) {
	cycle := map[string]any{}
	cycle["self"] = cycle
	for _, v := range []any{func() {}, panicky{}, cycle} {
		out, err := json.Marshal(redact.Redact(v))
		if err != nil || !strings.Contains(string(out), "UNSERIALIZABLE") {
			t.Errorf("%T: %s %v", v, out, err)
		}
	}
}

func TestRedactJSON(t *testing.T) {
	c := canary.NewSet()
	in := `{"a":[{"Password":"` + c.Secret("p") + `","n":9007199254740993}],"note":"token=` + c.Secret("t") + ` <ok>"}`
	out, err := redact.RedactJSON([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	c.AssertClean(t, "RedactJSON", out)
	want := `{"a":[{"Password":"[REDACTED]","n":9007199254740993}],"note":"token=[REDACTED] <ok>"}`
	if string(out) != want {
		t.Errorf("got %s", out)
	}
	for _, bad := range []string{"", "{", `{} {}`, `{"password":"x"} trailing`} {
		if out, err := redact.RedactJSON([]byte(bad)); err == nil || out != nil {
			t.Errorf("RedactJSON(%q) = %q, %v", bad, out, err)
		}
	}
}
