package canary_test

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/anhtn1980/opennetmanager/internal/redact"
	"github.com/anhtn1980/opennetmanager/test/canary"
)

// TestMain doubles as a stand-in for pg_dump, so the harness can be tested
// without PostgreSQL.
func TestMain(m *testing.M) {
	switch os.Getenv("CANARY_FAKE_PGDUMP") {
	case "ok":
		fmt.Printf("args: %s\ncopy: %s\n", strings.Join(os.Args[1:3], " "), os.Getenv("CANARY_ROW"))
		os.Exit(0)
	case "fail":
		fmt.Fprintln(os.Stderr, "connection failed: password=hunter2-fake")
		os.Exit(1)
	case "empty":
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// recorder captures failures instead of failing the real test.
type recorder struct {
	testing.TB
	failures []string
}

func (r *recorder) Helper()                   {}
func (r *recorder) Error(a ...any)            { r.failures = append(r.failures, fmt.Sprint(a...)) }
func (r *recorder) Errorf(f string, a ...any) { r.Error(fmt.Sprintf(f, a...)) }

func TestScanFindsEncodings(t *testing.T) {
	c := canary.NewSet()
	s := c.Secret("p")
	if other := c.Secret("q"); other == s || !strings.HasPrefix(s, "CANARY-FAKE-") {
		t.Fatalf("not unique or not obviously fake: %s %s", s, other)
	}
	c = c.Without("CANARY-FAKE-unrelated")
	cases := []string{s, `\x` + hex.EncodeToString([]byte(s)), strings.ToUpper(hex.EncodeToString([]byte(s))),
		url.QueryEscape(s)}
	for _, prefix := range []string{"", "a", "ab"} {
		cases = append(cases, base64.StdEncoding.EncodeToString([]byte(prefix+s+"tail")),
			base64.RawURLEncoding.EncodeToString([]byte(prefix+s)))
	}
	for _, data := range cases {
		if got := c.Scan([]byte("x " + data + " y")); len(got) != 1 || got[0].Label != "p" {
			t.Errorf("Scan(%q) = %v", data, got)
		}
	}
	if got := c.Scan([]byte("nothing here")); got != nil {
		t.Errorf("false positive: %v", got)
	}
	c.Add("quoted", `fake"quote<value`)
	if got := c.Scan([]byte(`{"v":"fake\"quote\u003cvalue"}`)); len(got) != 1 {
		t.Errorf("JSON escaping: %v", got)
	}
}

func TestPlainSecretIsNotRecognisedByRedactor(t *testing.T) {
	s := canary.NewSet().Secret("p")
	if redact.String(s) != s {
		t.Error("the redactor recognises canaries; leak tests would prove nothing")
	}
}

func TestAssertClean(t *testing.T) {
	r := &recorder{TB: t}
	c := canary.NewSet()
	c.AssertClean(r, "empty set", nil)
	s := c.Secret("p")
	c.AssertClean(r, "buffer", []byte(s))
	c.Without(s).Secret("other")
	if len(r.failures) != 2 || strings.Contains(strings.Join(r.failures, ""), s) {
		t.Errorf("failures = %q", r.failures)
	}
	defer func() {
		if recover() == nil {
			t.Error("short secret accepted")
		}
	}()
	c.Add("short", "abc")
}

func TestResponse(t *testing.T) {
	c := canary.NewSet()
	body, cookie, token := c.Secret("body"), c.Secret("cookie"), c.APIToken()
	rec := httptest.NewRecorder()
	http.SetCookie(rec, &http.Cookie{Name: "s", Value: cookie})
	_, _ = io.WriteString(rec, body+" "+token)
	resp := rec.Result()

	leaks, err := c.ScanResponse(resp)
	if err != nil || len(leaks) != 3 {
		t.Fatalf("leaks = %v, %v", leaks, err)
	}
	if again, _ := io.ReadAll(resp.Body); !strings.Contains(string(again), body) {
		t.Error("body was consumed")
	}
	resp = rec.Result()
	resp.Body = io.NopCloser(strings.NewReader(token))
	resp.Header = http.Header{}
	c.Without(token).AssertCleanResponse(t, resp)
}

func TestDump(t *testing.T) {
	c := canary.NewSet()
	s := c.Secret("row")
	dump := func(mode string) canary.Dump {
		return canary.Dump{
			DSN: "postgres://example.net/onm", Bin: os.Args[0],
			Env: append(os.Environ(), "CANARY_FAKE_PGDUMP="+mode, "CANARY_ROW="+s),
		}
	}
	data, err := dump("ok").Data(context.Background())
	if err != nil || !strings.Contains(string(data), "args: --data-only --no-password") {
		t.Fatalf("%q %v", data, err)
	}
	for _, d := range []canary.Dump{dump("ok"), dump("fail"), dump("empty"), {}, {DSN: "x", Bin: "no-such-pg_dump"}} {
		r := &recorder{TB: t}
		c.AssertCleanDump(r, context.Background(), d)
		if len(r.failures) != 1 || strings.Contains(r.failures[0], "hunter2") || strings.Contains(r.failures[0], s) {
			t.Errorf("failures = %q", r.failures)
		}
	}
}
