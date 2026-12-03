// Package canary mints obviously fake secrets and searches test output for
// them, to prove that secrets do not leak (SPEC-004 §8, SEC-023, SEC-024,
// SEC-044; SPEC-001 AC-7).
//
// Usage:
//
//	c := canary.NewSet()
//	password := c.Secret("password")       // feed into the code under test
//	token := c.APIToken()
//	pemBlock := c.PrivateKeyPEM()
//
//	c.AssertClean(t, "log", logBuffer.Bytes())
//	c.AssertCleanResponse(t, resp)         // status line excluded; body stays readable
//	c.AssertCleanDump(t, ctx, canary.Dump{DSN: dsn}) // pg_dump --data-only
//
// For the one response allowed to show a secret (createOwnToken, CARD-M1-39),
// scan with c.Without(token). Secrets obtained from the code under test, such
// as a generated setup token, are added with c.Add.
//
// Scans find a secret in clear and as hex (including bytea dumps), base64,
// URL-encoded or JSON-escaped text. They cannot see into compressed,
// encrypted or hashed data.
//
// Minted secrets deliberately match no redaction pattern (except APIToken and
// PrivateKeyPEM, which have the real shape), so a clean result is not an
// artefact of the redactor recognising the test value.
package canary

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
)

const marker = "CANARY-FAKE"

// Set is a collection of canary secrets. It is not safe for concurrent writes.
type Set struct{ secrets []secret }

type secret struct{ label, value string }

// Leak is one secret found in scanned data. It never contains the value.
type Leak struct{ Label, Encoding string }

func (l Leak) String() string { return fmt.Sprintf("secret %q (%s)", l.Label, l.Encoding) }

// NewSet returns an empty set.
func NewSet() *Set { return &Set{} }

func random() string {
	var b [24]byte
	_, _ = rand.Read(b[:]) // never fails since Go 1.24
	return hex.EncodeToString(b[:])
}

// Secret mints a unique fake secret.
func (s *Set) Secret(label string) string {
	v := marker + "-" + random()
	s.Add(label, v)
	return v
}

// APIToken mints a fake token with the shape of a real one (onm_ prefix).
func (s *Set) APIToken() string {
	v := "onm_CANARYFAKE" + random()
	s.Add("api-token", v)
	return v
}

// PrivateKeyPEM mints a fake PEM block. Only its body line is searched for.
func (s *Set) PrivateKeyPEM() string {
	body := "CANARYFAKE" + random()
	s.Add("private-key", body)
	// Assembled at run time so that secret scanners ignore this source file.
	kind := "PRIVATE " + "KEY"
	return "-----BEGIN " + kind + "-----\n" + body + "\n-----END " + kind + "-----\n"
}

// Add registers a secret produced elsewhere. Values under 8 bytes are
// rejected with a panic because they would match by chance.
func (s *Set) Add(label, value string) {
	if len(value) < 8 {
		panic("canary: secret " + label + " is too short to search for")
	}
	s.secrets = append(s.secrets, secret{label, value})
}

// Without returns a copy of the set that no longer searches for value.
func (s *Set) Without(value string) *Set {
	return &Set{slices.DeleteFunc(slices.Clone(s.secrets), func(x secret) bool {
		return x.value == value || strings.Contains(value, x.value)
	})}
}

// Scan returns the secrets present in data, in any supported encoding.
func (s *Set) Scan(data []byte) []Leak {
	var leaks []Leak
	for _, x := range s.secrets {
		for _, e := range encodings(x.value) {
			if bytes.Contains(data, []byte(e.needle)) {
				leaks = append(leaks, Leak{x.label, e.name})
				break
			}
		}
	}
	return leaks
}

type encoding struct{ name, needle string }

func encodings(v string) []encoding {
	h := hex.EncodeToString([]byte(v))
	out := []encoding{{"plain", v}, {"hex", h}, {"hex", strings.ToUpper(h)}, {"url", url.QueryEscape(v)}}
	if j, err := json.Marshal(v); err == nil {
		out = append(out, encoding{"json", string(j[1 : len(j)-1])})
	}
	// A value inside a longer base64 stream can start at any of three
	// alignments; search for the whole 3-byte groups of each.
	for skip := range 3 {
		part := []byte(v[skip:])
		part = part[:len(part)/3*3]
		if len(part) < 6 {
			continue
		}
		out = append(out,
			encoding{"base64", base64.StdEncoding.EncodeToString(part)},
			encoding{"base64url", base64.URLEncoding.EncodeToString(part)})
	}
	return out
}

// AssertClean fails the test if data contains any secret of the set. where
// names the data in the failure message. An empty set also fails.
func (s *Set) AssertClean(t testing.TB, where string, data []byte) {
	t.Helper()
	if len(s.secrets) == 0 {
		t.Errorf("canary: %s: the set is empty, the scan would prove nothing", where)
		return
	}
	for _, l := range s.Scan(data) {
		t.Errorf("canary: %s leaks %s", where, l)
	}
}

// ScanResponse scans the headers (including Set-Cookie), trailers and body of
// resp. The body is read and replaced so the caller can still consume it.
func (s *Set) ScanResponse(resp *http.Response) ([]Leak, error) {
	data, err := responseBytes(resp)
	if err != nil {
		return nil, err
	}
	return s.Scan(data), nil
}

// AssertCleanResponse is AssertClean for an HTTP response.
func (s *Set) AssertCleanResponse(t testing.TB, resp *http.Response) {
	t.Helper()
	data, err := responseBytes(resp)
	if err != nil {
		t.Errorf("canary: cannot read response: %v", err)
		return
	}
	s.AssertClean(t, "HTTP response", data)
}

func responseBytes(resp *http.Response) ([]byte, error) {
	var buf bytes.Buffer
	var body []byte
	if resp.Body != nil {
		var err error
		if body, err = io.ReadAll(resp.Body); err != nil {
			return nil, err
		}
		_ = resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(body))
	}
	// Trailers are only populated once the body has been read.
	for _, h := range []http.Header{resp.Header, resp.Trailer} {
		if err := h.Write(&buf); err != nil {
			return nil, err
		}
	}
	buf.Write(body)
	return buf.Bytes(), nil
}
