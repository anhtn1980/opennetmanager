package httpx

import (
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type position struct {
	Name string `json:"n"`
	ID   int64  `json:"i"`
}

func wantProblem(t *testing.T, err error, code Code) {
	t.Helper()
	var p *Problem
	if !errors.As(err, &p) || p.Code != code {
		t.Errorf("error = %v, want %s", err, code)
	}
}

func TestCursor(t *testing.T) {
	c := NewRandomCursorCodec()
	scope := func(target string) string { return CursorScope(httptest.NewRequest(http.MethodGet, target, nil)) }
	first := scope("/api/v1/sites?sort=name&q=a")
	cursor, err := c.Encode(first, position{"hq", 7})
	if err != nil {
		t.Fatal(err)
	}
	// The order of parameters, limit and cursor do not change the scope.
	var got position
	if err := c.Decode(scope("/api/v1/sites?q=a&limit=5&cursor=x&sort=name"), cursor, &got); err != nil || got != (position{"hq", 7}) {
		t.Fatalf("decode = %+v, %v", got, err)
	}

	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || raw[0] != cursorVersion {
		t.Fatalf("version byte: %v %v", raw, err)
	}
	for i := range raw {
		bad := append([]byte(nil), raw...)
		bad[i] ^= 1
		wantProblem(t, c.Decode(first, base64.RawURLEncoding.EncodeToString(bad), &got), CodeInvalidRequest)
	}
	for _, bad := range []string{"", "!", "AQ", cursor[:len(cursor)-2], cursor + "A", strings.Repeat("A", 600)} {
		wantProblem(t, c.Decode(first, bad, &got), CodeInvalidRequest)
	}
	wantProblem(t, c.Decode(scope("/api/v1/sites?sort=name&q=b"), cursor, &got), CodeInvalidRequest)
	wantProblem(t, c.Decode(scope("/api/v1/jobs?sort=name&q=a"), cursor, &got), CodeInvalidRequest)
	wantProblem(t, NewRandomCursorCodec().Decode(first, cursor, &got), CodeInvalidRequest)
	var wrongShape []int
	wantProblem(t, c.Decode(first, cursor, &wrongShape), CodeInvalidRequest)

	if _, err := c.Encode(first, strings.Repeat("a", 600)); err == nil {
		t.Error("oversized cursor accepted")
	}
	if _, err := c.Encode(first, func() {}); err == nil {
		t.Error("unencodable position accepted")
	}
}

func TestCursorKey(t *testing.T) {
	if _, err := NewCursorCodec(make([]byte, 31)); err == nil {
		t.Error("short key accepted")
	}
	key := []byte(strings.Repeat("k", 32))
	a, err := NewCursorCodec(key)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewCursorCodec(key)
	cursor, _ := a.Encode("s", 1)
	var n int
	if err := b.Decode("s", cursor, &n); err != nil || n != 1 {
		t.Errorf("same key: %d, %v", n, err)
	}
}

func TestParseLimit(t *testing.T) {
	for query, want := range map[string]int{
		"": 50, "limit=1": 1, "limit=200": 200,
		"limit=0": 0, "limit=201": 0, "limit=-1": 0, "limit=": 0, "limit=x": 0, "limit=1&limit=2": 0,
	} {
		q, err := url.ParseQuery(query)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ParseLimit(q)
		if got != want {
			t.Errorf("%q: %d, want %d", query, got, want)
		}
		if want == 0 {
			wantProblem(t, err, CodeInvalidRequest)
		} else if err != nil {
			t.Errorf("%q: %v", query, err)
		}
	}
}

func TestETag(t *testing.T) {
	current := VersionETag(3)
	h := http.Header{}
	SetETag(h, current)
	if h.Get("ETag") != `"v3"` {
		t.Errorf("ETag = %q", h.Get("ETag"))
	}
	for value, want := range map[string]Code{
		`"v3"`: "", `"v1", "v3"`: "",
		"": CodePreconditionRequired, " ": CodePreconditionRequired,
		`"v2"`: CodePreconditionFailed, `W/"v3"`: CodePreconditionFailed, "*": CodePreconditionFailed, "v3": CodePreconditionFailed,
	} {
		h := http.Header{}
		if value != "" {
			h.Set("If-Match", value)
		}
		err := CheckIfMatch(h, current)
		if want == "" {
			if err != nil {
				t.Errorf("%q: %v", value, err)
			}
			continue
		}
		wantProblem(t, err, want)
	}
}
