package httpx

import (
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// SEC-018, T-09: a small, deeply nested body on a public operation must stay
// cheap. Formatting the library's error texts once cost gigabytes here.
func TestNestedBodyIsCheap(t *testing.T) {
	p, _ := newProblems(t)
	h := newValidator(t, p, ValidatorOptions{}).Middleware(http.NotFoundHandler())
	deep := strings.Repeat("[", 9999) + strings.Repeat("]", 9999)
	for name, body := range map[string]string{
		"one value":   `{"username":` + deep + `,"password":"b"}`,
		"four values": `{"username":` + deep + `,"password":` + deep + `,"x":` + deep + `,"y":` + deep + `}`,
	} {
		t.Run(name, func(t *testing.T) {
			r := call{method: "POST", target: "/api/v1/auth/login", contentType: jsonType, body: body}.request()
			w := httptest.NewRecorder()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			h.ServeHTTP(w, r)
			runtime.ReadMemStats(&after)
			if w.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status %d: %s", w.Code, w.Body)
			}
			if got := after.TotalAlloc - before.TotalAlloc; got > 64<<20 {
				t.Errorf("allocated %d MiB for a %d byte body", got>>20, len(body))
			}
		})
	}
}

// SEC-018: text that a decoder would silently replace with U+FFFD is refused.
func TestBodyTextEncoding(t *testing.T) {
	p, _ := newProblems(t)
	h := newValidator(t, p, ValidatorOptions{}).Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	login := func(username string) call {
		return call{method: "POST", target: "/api/v1/auth/login", contentType: jsonType, body: `{"username":"` + username + `","password":"b"}`}
	}
	for name, tt := range map[string]struct {
		call     call
		accepted bool
	}{
		"invalid byte":           {call: login("a\xff")},
		"overlong sequence":      {call: call{method: "POST", target: "/api/v1/sites", contentType: jsonType, body: "{\"name\":\"a\xc0\xaf\",\"slug\":\"hq\"}"}},
		"encoded surrogate":      {call: login("\xed\xa0\x80")},
		"invalid member name":    {call: call{method: "POST", target: "/api/v1/auth/login", contentType: jsonType, body: "{\"username\":\"a\",\"password\":\"b\",\"\xff\":1}"}},
		"lone high surrogate":    {call: login(`\ud800`)},
		"lone low surrogate":     {call: login(`\uDC00`)},
		"high then character":    {call: login(`\ud800a`)},
		"high then other escape": {call: login(`\ud800\u0041`)},
		"high then high":         {call: login(`\ud800\ud800`)},
		"surrogate pair":         {call: login(`\ud83d\ude00`), accepted: true},
		"plain escape":           {call: login(`\u00e9\n\"`), accepted: true},
		"escaped backslash":      {call: login(`\\ud800`), accepted: true},
		"multi-byte text":        {call: login("Hòa 😀 \ufffd"), accepted: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, tt.call.request())
			if tt.accepted {
				if w.Code != http.StatusNoContent {
					t.Fatalf("rejected: %s", w.Body)
				}
				return
			}
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status %d: %s", w.Code, w.Body)
			}
			if b := decodeProblem(t, w); b.Code != CodeInvalidRequest {
				t.Errorf("code = %s", b.Code)
			}
		})
	}
}

// SEC-023: for an operation with secrets, a number is only repeated in a
// pointer where it is an array index.
func TestSecretPointersAndNumbers(t *testing.T) {
	p, _ := newProblems(t)
	h := newValidator(t, p, ValidatorOptions{}).Middleware(http.NotFoundHandler())
	const number = "123456789012"
	user := func(roles string) call {
		return call{method: "POST", target: "/api/v1/users", contentType: jsonType, body: `{"username":"abc","display_name":"d","password":"123456789012x","roles":` + roles + `}`}
	}
	for name, tt := range map[string]struct {
		call    call
		pointer string
	}{
		"root member":    {call{method: "POST", target: "/api/v1/auth/login", contentType: jsonType, body: `{"username":"a","password":"b","` + number + `":1}`}, ""},
		"member of item": {user(`[{"role":"viewer","site_id":null,"` + number + `":1}]`), "/roles/0"},
		"object instead": {user(`{"` + number + `":1}`), "/roles"},
		"array index":    {user(`[{"role":"root","site_id":null}]`), "/roles/0/role"},
		"without secret": {call{method: "POST", target: "/api/v1/sites", contentType: jsonType, body: `{"name":"hq","slug":"hq","42":1}`}, "/42"},
	} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, tt.call.request())
			b := decodeProblem(t, w)
			if len(b.Errors) != 1 || b.Errors[0].Pointer != tt.pointer {
				t.Errorf("errors = %+v, want pointer %q", b.Errors, tt.pointer)
			}
			if tt.pointer != "/42" && strings.Contains(w.Body.String(), number+`"`) {
				t.Errorf("echoed: %s", w.Body)
			}
		})
	}
}

func TestFieldErrorsAreBounded(t *testing.T) {
	p, _ := newProblems(t)
	h := newValidator(t, p, ValidatorOptions{}).Middleware(http.NotFoundHandler())
	var members strings.Builder
	for i := range 500 {
		members.WriteString(`,"m` + strconv.Itoa(i) + `":1`)
	}
	for name, body := range map[string]string{
		"many items":   `{"username":"abc","display_name":"d","password":"123456789012","roles":[` + strings.Repeat(`1,`, 2000) + `1]}`,
		"many members": `{"username":"abc","display_name":"d","password":"123456789012","roles":[]` + members.String() + `}`,
	} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, call{method: "POST", target: "/api/v1/users", contentType: jsonType, body: body}.request())
			if b := decodeProblem(t, w); w.Code != http.StatusUnprocessableEntity || len(b.Errors) == 0 || len(b.Errors) > maxFieldErrors {
				t.Errorf("status %d, %d errors", w.Code, len(b.Errors))
			}
		})
	}
}
