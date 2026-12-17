package httpx

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

const (
	jsonType  = "application/json"
	mergeType = "application/merge-patch+json"
	siteID    = "0b8f1c9e-1d2a-4c3b-9e4f-5a6b7c8d9e0f"
)

type call struct {
	method, target, contentType, body string
	header                            map[string]string
}

func (c call) request() *http.Request {
	var body io.Reader
	if c.body != "" {
		body = strings.NewReader(c.body)
	}
	r := httptest.NewRequest(c.method, c.target, body)
	if c.contentType != "" {
		r.Header.Set("Content-Type", c.contentType)
	}
	for k, v := range c.header {
		r.Header.Set(k, v)
	}
	return r
}

func newValidator(t *testing.T, p *Problems, opts ValidatorOptions) *Validator {
	t.Helper()
	v, err := NewValidator(p, opts)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestRequestValidation(t *testing.T) {
	p, logs := newProblems(t)
	v := newValidator(t, p, ValidatorOptions{})
	login := func(body string) call {
		return call{method: "POST", target: "/api/v1/auth/login", contentType: jsonType, body: body}
	}
	ifMatch := map[string]string{"If-Match": `"v1"`}
	tests := []struct {
		name   string
		call   call
		code   Code // "" means accepted
		fields []string
	}{
		{name: "valid body", call: login(`{"username":"a","password":"hunter2"}`)},
		{name: "charset", call: call{method: "POST", target: "/api/v1/auth/login", contentType: "Application/JSON; charset=UTF-8", body: `{"username":"a","password":"b"}`}},
		{name: "no body expected", call: call{method: "GET", target: "/health"}},
		{name: "valid query", call: call{method: "GET", target: "/api/v1/sites?limit=200"}},
		{name: "uuid v7 path", call: call{method: "GET", target: "/api/v1/users/01a281c2-11ea-7a2f-af04-57a420d2b894"}},
		{name: "uuid v4 path", call: call{method: "GET", target: "/api/v1/users/7c9e6679-7425-40de-944b-e07fc1f90ae7"}},
		{name: "valid merge patch with null", call: call{method: "PATCH", target: "/api/v1/auth/me", contentType: mergeType, body: `{"email":null}`, header: ifMatch}},

		{name: "malformed JSON", call: login(`{"username":`), code: CodeInvalidRequest},
		{name: "trailing data", call: login(`{"username":"a","password":"b"} x`), code: CodeInvalidRequest},
		{name: "two values", call: login(`{}{}`), code: CodeInvalidRequest},
		{name: "duplicate member", call: login(`{"username":"a","password":"b","username":"c"}`), code: CodeInvalidRequest},
		{name: "missing body", call: call{method: "POST", target: "/api/v1/auth/login"}, code: CodeInvalidRequest},
		{name: "body not expected", call: call{method: "GET", target: "/health", contentType: jsonType, body: `{}`}, code: CodeInvalidRequest},
		{name: "unknown query", call: call{method: "GET", target: "/api/v1/sites?nope=1"}, code: CodeInvalidRequest, fields: []string{"#/query/nope unknown_parameter"}},
		{name: "query type", call: call{method: "GET", target: "/api/v1/sites?limit=ten"}, code: CodeInvalidRequest, fields: []string{"#/query/limit type"}},
		{name: "query range", call: call{method: "GET", target: "/api/v1/sites?limit=201"}, code: CodeInvalidRequest, fields: []string{"#/query/limit maximum"}},
		{name: "repeated scalar", call: call{method: "GET", target: "/api/v1/sites?limit=1&limit=2"}, code: CodeInvalidRequest, fields: []string{"#/query/limit repeated"}},
		{name: "bad query string", call: call{method: "GET", target: "/api/v1/sites?limit=%zz"}, code: CodeInvalidRequest},
		{name: "header pattern", call: call{method: "POST", target: "/api/v1/sites", contentType: jsonType, body: `{"name":"hq"}`, header: map[string]string{"Idempotency-Key": "no spaces!"}}, code: CodeInvalidRequest, fields: []string{"#/header/Idempotency-Key pattern"}},

		{name: "unknown member", call: call{method: "POST", target: "/api/v1/sites", contentType: jsonType, body: `{"name":"hq","slug":"hq","colour":"red"}`}, code: CodeValidationFailed, fields: []string{"/colour unknown_member"}},
		{name: "missing member", call: call{method: "POST", target: "/api/v1/sites", contentType: jsonType, body: `{"slug":"hq"}`}, code: CodeValidationFailed, fields: []string{"/name required"}},
		{name: "wrong type", call: login(`[1]`), code: CodeValidationFailed, fields: []string{" type"}},
		{name: "too short", call: login(`{"username":"","password":"b"}`), code: CodeValidationFailed, fields: []string{"/username min_length"}},
		{name: "nested", call: call{method: "POST", target: "/api/v1/setup", contentType: jsonType, body: `{"setup_token":"0123456789abcdef","admin":{"username":"a b","display_name":"d","password":"123456789012"},"site":{"name":""}}`}, code: CodeValidationFailed, fields: []string{"/admin/username pattern", "/site/name min_length"}},
		{name: "array item", call: call{method: "POST", target: "/api/v1/users", contentType: jsonType, body: `{"username":"abc","display_name":"d","password":"123456789012","roles":[{"role":"root","site_id":null}]}`}, code: CodeValidationFailed, fields: []string{"/roles/0/role enum"}},
		{name: "uuid format", call: call{method: "POST", target: "/api/v1/users", contentType: jsonType, body: `{"username":"abc","display_name":"d","password":"123456789012","roles":[{"role":"viewer","site_id":"zzz"}]}`}, code: CodeValidationFailed, fields: []string{"/roles/0/site_id format"}},
		{name: "uuid path format", call: call{method: "GET", target: "/api/v1/users/not-a-uuid"}, code: CodeInvalidRequest, fields: []string{"#/path/userId format"}},
		{name: "uuid version 9", call: call{method: "GET", target: "/api/v1/users/01a281c2-11ea-9a2f-af04-57a420d2b894"}, code: CodeInvalidRequest, fields: []string{"#/path/userId format"}},
		{name: "patch not nullable", call: call{method: "PATCH", target: "/api/v1/auth/me", contentType: mergeType, body: `{"display_name":null}`, header: ifMatch}, code: CodeValidationFailed, fields: []string{"/display_name type"}},

		{name: "wrong media type", call: call{method: "POST", target: "/api/v1/auth/login", contentType: "text/plain", body: `{}`}, code: CodeUnsupportedMediaType},
		{name: "no media type", call: call{method: "POST", target: "/api/v1/auth/login", body: `{}`}, code: CodeUnsupportedMediaType},
		{name: "wrong charset", call: call{method: "POST", target: "/api/v1/auth/login", contentType: "application/json; charset=latin1", body: `{}`}, code: CodeUnsupportedMediaType},
		{name: "json for patch", call: call{method: "PATCH", target: "/api/v1/auth/me", contentType: jsonType, body: `{}`, header: ifMatch}, code: CodeUnsupportedMediaType},

		{name: "too large", call: login(`{"username":"` + strings.Repeat("a", DefaultMaxBodyBytes) + `"}`), code: CodePayloadTooLarge},
		{name: "if-match missing", call: call{method: "PATCH", target: "/api/v1/auth/me", contentType: mergeType, body: `{"locale":"en"}`}, code: CodePreconditionRequired},
		{name: "schema before if-match", call: call{method: "PATCH", target: "/api/v1/auth/me", contentType: mergeType, body: `{"x":1}`}, code: CodeValidationFailed},
		{name: "unknown path", call: call{method: "GET", target: "/api/v1/nope"}, code: CodeNotFound},
		{name: "unknown method", call: call{method: "DELETE", target: "/health"}, code: CodeNotFound},
		{name: "unclean path", call: call{method: "GET", target: "/api/v1//sites"}, code: CodeNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reached := false
			h := v.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				reached = true
				got, err := io.ReadAll(r.Body)
				if err != nil || string(got) != tt.call.body {
					t.Errorf("handler read %q, %v", got, err)
				}
				w.WriteHeader(http.StatusNoContent)
			}))
			w := httptest.NewRecorder()
			h.ServeHTTP(w, tt.call.request())
			if tt.code == "" {
				if !reached {
					t.Fatalf("rejected: %s", w.Body)
				}
				return
			}
			if reached {
				t.Fatal("handler reached")
			}
			b := decodeProblem(t, w)
			if b.Code != tt.code {
				t.Fatalf("code = %s, body %s", b.Code, w.Body)
			}
			if tt.fields != nil {
				var got []string
				for _, f := range b.Errors {
					got = append(got, f.Pointer+" "+f.Code)
				}
				if !slices.Equal(got, tt.fields) {
					t.Errorf("fields = %q, want %q", got, tt.fields)
				}
			}
		})
	}
	if logs.Len() != 0 {
		t.Errorf("request failures were logged: %s", logs)
	}
}

// SEC-023: nothing a client sent to an operation with secrets comes back.
func TestSecretsAreNeverEchoed(t *testing.T) {
	p, logs := newProblems(t)
	v := newValidator(t, p, ValidatorOptions{})
	const canary = "CANARY7f3a"
	for name, c := range map[string]call{
		"short password": {method: "POST", target: "/api/v1/setup", body: `{"setup_token":"` + canary + `","admin":{"username":"abc","display_name":"d","password":"` + canary + `"}}`},
		"member name":    {method: "POST", target: "/api/v1/auth/login", body: `{"username":"a","password":"b","` + canary + `":1}`},
		"wrong type":     {method: "POST", target: "/api/v1/auth/login", body: `{"username":"a","password":["` + canary + `"]}`},
		"oneOf secret":   {method: "POST", target: "/api/v1/credential-profiles", body: `{"name":"n","kind":"snmp_v2c","secret":{"community":"` + canary + `","` + canary + `":1}}`},
		"free map":       {method: "POST", target: "/api/v1/credential-profiles", body: `{"name":"n","kind":"snmp_v2c","params":{"` + canary + `":"` + canary + `"},"secret":"` + canary + `"}`},
		"malformed":      {method: "POST", target: "/api/v1/auth/login", body: `{"password":"` + canary},
	} {
		t.Run(name, func(t *testing.T) {
			c.contentType = jsonType
			w := httptest.NewRecorder()
			v.Middleware(http.NotFoundHandler()).ServeHTTP(w, c.request())
			if w.Code != 400 && w.Code != 422 {
				t.Fatalf("status %d: %s", w.Code, w.Body)
			}
			if strings.Contains(w.Body.String(), canary) {
				t.Errorf("echoed: %s", w.Body)
			}
		})
	}
	// A handler error of such an operation may quote the body: only its type is logged.
	w := httptest.NewRecorder()
	v.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		p.Fail(w, r, &testError{string(body)})
	})).ServeHTTP(w, call{method: "POST", target: "/api/v1/auth/login", contentType: jsonType, body: `{"username":"a","password":"` + canary + `"}`}.request())
	if w.Code != 500 || strings.Contains(w.Body.String()+logs.String(), canary) {
		t.Errorf("status %d, body %s, logs %s", w.Code, w.Body, logs)
	}
	// Without secrets the text helps the operator.
	v.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p.Fail(w, r, &testError{"pool exhausted"})
	})).ServeHTTP(httptest.NewRecorder(), call{method: "GET", target: "/api/v1/sites"}.request())
	if !strings.Contains(logs.String(), "pool exhausted") {
		t.Errorf("logs = %s", logs)
	}
}

type testError struct{ text string }

func (e *testError) Error() string { return e.text }

// The comma-separated and the repeated form of a list both reach validation.
func TestRepeatedListParameter(t *testing.T) {
	p, _ := newProblems(t)
	v := newValidator(t, p, ValidatorOptions{})
	var seen []string
	h := v.Middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = r.URL.Query()["tag"] }))
	h.ServeHTTP(httptest.NewRecorder(), call{method: "GET", target: "/api/v1/devices?tag=a&tag=b"}.request())
	if !slices.Equal(seen, []string{"a,b"}) {
		t.Errorf("tag = %q", seen)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, call{method: "GET", target: "/api/v1/devices?tag=a&tag=" + strings.Repeat("b", 41)}.request())
	if w.Code != 400 {
		t.Errorf("second value not validated: %d", w.Code)
	}
}

func TestOuterBodyLimit(t *testing.T) {
	p, _ := newProblems(t)
	h := newValidator(t, p, ValidatorOptions{}).Middleware(http.NotFoundHandler())
	r := call{method: "POST", target: "/api/v1/auth/login", contentType: jsonType, body: `{"username":"a","password":"b"}`}.request()
	w := httptest.NewRecorder()
	r.Body = http.MaxBytesReader(w, r.Body, 4)
	h.ServeHTTP(w, r)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status %d: %s", w.Code, w.Body)
	}
}

// Every operation of the contract can be matched, with its path parameters.
func TestEveryOperationMatches(t *testing.T) {
	p, _ := newProblems(t)
	v := newValidator(t, p, ValidatorOptions{})
	if len(v.ops) < 121 {
		t.Fatalf("%d operations", len(v.ops))
	}
	for pattern, op := range v.ops {
		target := op.route.Path
		for strings.Contains(target, "{") {
			from, to := strings.Index(target, "{"), strings.Index(target, "}")
			target = target[:from] + siteID + target[to+1:]
		}
		got, params := v.match(httptest.NewRequest(op.route.Method, target, nil))
		if got != op || len(params) != strings.Count(op.route.Path, "{") {
			t.Errorf("%s: matched %v with %v", pattern, got, params)
		}
		// SEC-005: no GET takes a body.
		if op.route.Method == http.MethodGet && op.route.Operation.RequestBody != nil {
			t.Errorf("%s declares a body", pattern)
		}
	}
}

func TestResponseValidation(t *testing.T) {
	p, logs := newProblems(t)
	strict := newValidator(t, p, ValidatorOptions{ValidateResponses: true})
	reply := func(status int, contentType, body string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", contentType)
			w.Header().Set("X-Test", "kept")
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		})
	}
	for name, tt := range map[string]struct {
		handler http.Handler
		status  int
	}{
		"matching":           {reply(200, jsonType, `{"status":"ok"}`), 200},
		"missing member":     {reply(200, jsonType, `{}`), 500},
		"wrong value":        {reply(200, jsonType, `{"status":"CANARY"}`), 500},
		"wrong content type": {reply(200, "text/plain", "ok"), 500},
		"empty body":         {reply(200, jsonType, ""), 500},
		"undeclared status":  {reply(201, jsonType, `{"status":"ok"}`), 500},
		"declared problem":   {http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { p.Write(w, r, &Problem{Code: CodeInternalError}) }), 500},
	} {
		t.Run(name, func(t *testing.T) {
			logs.Reset()
			w := httptest.NewRecorder()
			strict.Middleware(tt.handler).ServeHTTP(w, call{method: "GET", target: "/health"}.request())
			if w.Code != tt.status {
				t.Fatalf("status %d: %s; logs %s", w.Code, w.Body, logs)
			}
			failed := strings.Contains(logs.String(), "does not match the contract")
			if wantFailed := tt.status == 500 && name != "declared problem"; failed != wantFailed {
				t.Errorf("logged failure = %v: %s", failed, logs)
			}
			if strings.Contains(logs.String(), "CANARY") {
				t.Errorf("response value logged: %s", logs)
			}
			if tt.status == 200 && (w.Header().Get("X-Test") != "kept" || w.Body.String() != `{"status":"ok"}`) {
				t.Errorf("response changed: %v %s", w.Header(), w.Body)
			}
		})
	}
	// Off by default.
	w := httptest.NewRecorder()
	newValidator(t, p, ValidatorOptions{}).Middleware(reply(200, jsonType, `{}`)).ServeHTTP(w, call{method: "GET", target: "/health"}.request())
	if w.Code != 200 {
		t.Errorf("status %d", w.Code)
	}
}

func TestDeferIfMatch(t *testing.T) {
	p, _ := newProblems(t)
	v := newValidator(t, p, ValidatorOptions{DeferIfMatch: true})
	for _, replay := range []bool{true, false} {
		lookup := false
		next := v.RequireIfMatch(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Error("handler reached without precondition")
		}))
		chain := v.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			lookup = true
			if replay {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		}))
		request := call{method: "PATCH", target: "/api/v1/auth/me", contentType: mergeType, body: `{"email":null}`}
		w := httptest.NewRecorder()
		chain.ServeHTTP(w, request.request())
		want := http.StatusPreconditionRequired
		if replay {
			want = http.StatusNoContent
		}
		if !lookup || w.Code != want {
			t.Fatalf("replay=%t: lookup=%t, status=%d, want %d", replay, lookup, w.Code, want)
		}
	}
}

func TestRequireIfMatchFailsClosedWithoutValidation(t *testing.T) {
	p, _ := newProblems(t)
	v := newValidator(t, p, ValidatorOptions{DeferIfMatch: true})
	next := v.RequireIfMatch(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("handler reached without validated operation")
	}))
	w := httptest.NewRecorder()
	next.ServeHTTP(w, httptest.NewRequest(http.MethodPatch, "/api/v1/auth/me", nil))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status %d, want internal server error", w.Code)
	}
}
