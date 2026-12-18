//go:build contract

// Package secrets_test proves SEC-023 for every operation of the API contract
// (CARD-M1-39, SPEC-005 §3.7): no response, log line or database row ever
// shows a secret, except the one-time API token value in the single
// createOwnToken response (x-onm-secret-once).
package secrets_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"

	"github.com/anhtn1980/opennetmanager/internal/api/gen/spec"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
	"github.com/anhtn1980/opennetmanager/test/canary"
)

const (
	adminName  = "chief"
	helperName = "helper"
)

// operation is one method and path of the contract.
type operation struct {
	method, path, id, milestone string
	body                        bool
	params                      []*openapi3.Parameter
}

func operations(t *testing.T, doc *openapi3.T) []operation {
	t.Helper()
	var out []operation
	for _, path := range slices.Sorted(maps.Keys(doc.Paths.Map())) {
		item := doc.Paths.Value(path)
		for _, method := range slices.Sorted(maps.Keys(item.Operations())) {
			op := item.Operations()[method]
			milestone, _ := op.Extensions["x-onm-milestone"].(string)
			o := operation{method: method, path: path, id: op.OperationID, milestone: milestone, body: op.RequestBody != nil}
			for _, ref := range append(slices.Clone(item.Parameters), op.Parameters...) {
				if p := ref.Value; p != nil && p.In == openapi3.ParameterInPath {
					o.params = append(o.params, p)
				}
			}
			out = append(out, o)
		}
	}
	if len(out) == 0 {
		t.Fatal("the contract has no operations")
	}
	return out
}

// fixture holds the secrets and objects created through the real handlers.
type fixture struct {
	s       *server
	c       *canary.Set
	adminPW string
	admin   string // session id of the stepped-up administrator
	token   string // API token value, known once createOwnToken answered
}

// scanWith scans the status line's headers, Set-Cookie values and body of w.
func scanWith(t *testing.T, c *canary.Set, where string, w *httptest.ResponseRecorder) {
	t.Helper()
	r := w.Result()
	defer r.Body.Close()
	leaks, err := c.ScanResponse(r)
	if err != nil {
		t.Errorf("%s: read response: %v", where, err)
		return
	}
	for _, l := range leaks {
		t.Errorf("%s: response leaks %s", where, l)
	}
}

func (f *fixture) scan(where string, w *httptest.ResponseRecorder) {
	f.s.t.Helper()
	scanWith(f.s.t, f.c, where, w)
}

// send performs in, scans the response and returns it.
func (f *fixture) send(where string, in call) *httptest.ResponseRecorder {
	f.s.t.Helper()
	r := f.s.do(in)
	f.scan(where, r)
	return r
}

// tokenOutsideField reports where the createOwnToken response w shows token
// other than as the value of its top-level token field: in a header or
// trailer, or in any other body field, in each encoding the canary package
// searches for (plain, hex, URL, JSON, base64 and base64url).
func tokenOutsideField(t *testing.T, token string, w *httptest.ResponseRecorder) []string {
	t.Helper()
	only := canary.NewSet()
	only.Add("api-token", token)
	var found []string
	r := w.Result()
	var head strings.Builder
	for _, h := range []http.Header{r.Header, r.Trailer} {
		if err := h.Write(&head); err != nil {
			t.Fatal(err)
		}
	}
	for _, l := range only.Scan([]byte(head.String())) {
		found = append(found, "headers: "+l.String())
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("createOwnToken body is not a JSON object: %v", err)
	}
	if want, _ := json.Marshal(token); string(body["token"]) != string(want) {
		t.Errorf("createOwnToken token field is %s, want the token value", body["token"])
	}
	delete(body, "token")
	for _, name := range slices.Sorted(maps.Keys(body)) {
		for _, l := range only.Scan(body[name]) {
			found = append(found, "field "+name+": "+l.String())
		}
	}
	return found
}

// TestTokenOutsideFieldFindsEncodings proves the createOwnToken check is not
// blind: a response that carries the token only in its token field is clean,
// and copies in a header or another field, nested or not, in several
// encodings, are each reported (G-7 of the M1 security evidence).
func TestTokenOutsideFieldFindsEncodings(t *testing.T) {
	token := canary.NewSet().APIToken()
	// Headers count only when set before the status is written.
	clean := func(extra ...string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Location", "/api/v1/auth/tokens/"+uuid.NewString())
		for i := 0; i+1 < len(extra); i += 2 {
			w.Header().Set(extra[i], extra[i+1])
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": uuid.NewString(), "name": "contract canary", "token": token})
		return w
	}
	if found := tokenOutsideField(t, token, clean()); len(found) > 0 {
		t.Fatalf("a clean response is reported: %v", found)
	}
	b64 := base64.StdEncoding.EncodeToString([]byte(token))
	cases := map[string]func() *httptest.ResponseRecorder{
		"header base64": func() *httptest.ResponseRecorder { return clean("X-Debug", b64) },
		"header hex":    func() *httptest.ResponseRecorder { return clean("Etag", hex.EncodeToString([]byte(token))) },
		"field url": func() *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"token": token, "href": "/x?t=" + url.QueryEscape(token)})
			return w
		},
		"nested field base64url": func() *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"token": token,
				"meta": map[string]string{"k": base64.URLEncoding.EncodeToString([]byte("xy" + token))}})
			return w
		},
		"field plain": func() *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]any{"token": token, "prefix": token})
			return w
		},
	}
	for name, build := range cases {
		if found := tokenOutsideField(t, token, build()); len(found) == 0 {
			t.Errorf("%s: the copy of the token is not reported", name)
		}
	}
}

// loginAdmin starts a new administrator session and steps it up.
func (f *fixture) loginAdmin() {
	t := f.s.t
	t.Helper()
	r := f.send("login", call{method: http.MethodPost, path: "/api/v1/auth/login",
		body: jsonBody(t, map[string]string{"username": adminName, "password": f.adminPW})})
	expect(t, r, http.StatusOK, "login")
	f.admin = sessionCookie(t, r)
	r = f.send("stepUp", call{method: http.MethodPost, path: "/api/v1/auth/step-up", cookie: f.admin,
		body: jsonBody(t, map[string]string{"password": f.adminPW})})
	expect(t, r, http.StatusOK, "stepUp")
}

// setupDigest is the stored form of a setup token (internal/auth/setup).
func setupDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// newFixture creates every M1 object that carries a secret through the real
// handlers: first-run setup with a setup token, the administrator and user
// passwords, an administrator's password reset, a user's own password change,
// a failed login and an API token.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	c := canary.NewSet()
	setupToken := c.Secret("setup-token")
	s := newServer(t, func(ctx context.Context, db *testdb.DB) {
		// What startSetup does when the server starts: store the digest of a
		// new token and its expiry. The token itself is printed only on the
		// console.
		value, _ := json.Marshal(setupDigest(setupToken))
		expires, _ := json.Marshal(time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
		for key, v := range map[string][]byte{"setup.token_hash": value, "setup.token_expires_at": expires} {
			if _, err := db.App.Exec(ctx, `INSERT INTO onm.setting (key, value) VALUES ($1, $2)
				ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, key, v); err != nil {
				t.Fatal(err)
			}
		}
	})
	f := &fixture{s: s, c: c, adminPW: c.Secret("admin-password")}

	r := f.send("completeSetup", call{method: http.MethodPost, path: "/api/v1/setup", body: jsonBody(t, map[string]any{
		"setup_token": setupToken,
		"admin":       map[string]any{"username": adminName, "display_name": "Chief", "password": f.adminPW},
	})})
	if r.Code/100 != 2 {
		t.Fatalf("completeSetup: status %d, body %s", r.Code, r.Body)
	}

	f.loginAdmin()
	// A refused login must not echo or log the password either. It comes from
	// another address so its backoff does not slow the logins that follow.
	r = f.send("login (refused)", call{method: http.MethodPost, path: "/api/v1/auth/login", from: "198.51.100.39:39000",
		body: jsonBody(t, map[string]string{"username": "nobody-here", "password": c.Secret("refused-password")})})
	expect(t, r, http.StatusUnauthorized, "login of an unknown account")

	initial := c.Secret("user-initial-password")
	r = f.send("createUser", call{method: http.MethodPost, path: "/api/v1/users", cookie: f.admin, body: jsonBody(t, map[string]any{
		"username": helperName, "display_name": "Helper", "password": initial,
		"roles": []map[string]any{{"role": "operator", "site_id": nil}},
	})})
	expect(t, r, http.StatusCreated, "createUser")
	helper := decode[struct {
		ID string `json:"id"`
	}](t, r).ID

	reset := c.Secret("user-reset-password")
	r = f.send("resetUserPassword", call{method: http.MethodPost, path: "/api/v1/users/" + helper + "/password", cookie: f.admin,
		body: jsonBody(t, map[string]any{"new_password": reset, "revoke_sessions": true})})
	expect(t, r, http.StatusNoContent, "resetUserPassword")

	r = f.send("login (helper)", call{method: http.MethodPost, path: "/api/v1/auth/login",
		body: jsonBody(t, map[string]string{"username": helperName, "password": reset})})
	expect(t, r, http.StatusOK, "login as the user with the reset password")
	helperSession := sessionCookie(t, r)
	r = f.send("changeOwnPassword", call{method: http.MethodPost, path: "/api/v1/auth/me/password", cookie: helperSession,
		body: jsonBody(t, map[string]string{"current_password": reset, "new_password": c.Secret("user-own-password")})})
	if r.Code/100 != 2 {
		t.Fatalf("changeOwnPassword: status %d, body %s", r.Code, r.Body)
	}

	// The one response that may show a secret: the token value, once.
	r = f.s.do(call{method: http.MethodPost, path: "/api/v1/auth/tokens", cookie: f.admin, body: jsonBody(t, map[string]any{
		"name": "contract canary", "scopes": []string{"site.read"},
		"expires_at": time.Now().Add(30 * 24 * time.Hour).UTC().Format(time.RFC3339),
	})})
	expect(t, r, http.StatusCreated, "createOwnToken")
	created := decode[struct {
		Token string `json:"token"`
	}](t, r)
	if !strings.HasPrefix(created.Token, "onm_") {
		t.Fatalf("createOwnToken returned no token value: %s", r.Body)
	}
	c.Add("api-token", created.Token)
	f.token = created.Token
	// Positive control: the full set does find the value in this response,
	// so a clean scan elsewhere is not a blind scanner.
	if leaks := c.Scan(r.Body.Bytes()); len(leaks) == 0 {
		t.Fatal("the canary scan does not find the token in the createOwnToken response")
	}
	scanWith(t, c.Without(created.Token), "createOwnToken", r)
	// The value may appear in the token field only, in any encoding.
	for _, leak := range tokenOutsideField(t, created.Token, r) {
		t.Errorf("createOwnToken shows the token value outside its x-onm-secret-once field: %s", leak)
	}

	r = f.send("listSites (token)", call{method: http.MethodGet, path: "/api/v1/sites", bearer: f.token})
	expect(t, r, http.StatusOK, "listSites with the API token")

	// First-run setup created the one active site that M1 allows.
	sites := decode[struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}](t, r).Items
	if len(sites) == 0 {
		t.Fatal("setup created no site")
	}
	site := sites[0].ID
	r = f.send("createLocation", call{method: http.MethodPost, path: "/api/v1/locations", cookie: f.admin,
		body: jsonBody(t, map[string]string{"site_id": site, "name": "Canary room", "kind": "room"})})
	expect(t, r, http.StatusCreated, "createLocation")
	return f
}

// pathValues fills the path parameters of op. Reads use the first item of
// the collection that the parameter indexes, so they return real objects;
// writes use values that match no object, so the sweep cannot delete or
// change the fixture.
func (f *fixture) pathValues(op operation, firstItem func(collection, field string) string) (string, bool) {
	path, real := op.path, true
	for _, p := range op.params {
		marker := "{" + p.Name + "}"
		collection, _, _ := strings.Cut(op.path, "/"+marker)
		field := "id"
		if !strings.HasSuffix(p.Name, "Id") {
			field = p.Name
		}
		value := ""
		if op.method == http.MethodGet {
			value = firstItem(collection, field)
		}
		if value == "" {
			real = false
			value = uuid.NewString()
			if p.Schema != nil && p.Schema.Value != nil && p.Schema.Value.Format != "uuid" {
				value = "contract-test-unknown"
			}
		}
		path = strings.Replace(path, marker, value, 1)
	}
	return path, real
}

// TestNoSecretInAnyResponse creates canary secrets through the real handlers,
// then calls every operation of the contract as a stepped-up administrator
// and scans every response, the structured log and a database dump.
func TestNoSecretInAnyResponse(t *testing.T) {
	doc, err := spec.Load()
	if err != nil {
		t.Fatal(err)
	}
	f := newFixture(t)

	lists := map[string][]map[string]any{}
	firstItem := func(collection, field string) string {
		items, ok := lists[collection]
		if !ok {
			r := f.send("GET "+collection, call{method: http.MethodGet, path: collection, cookie: f.admin})
			var page struct {
				Items []map[string]any `json:"items"`
			}
			if r.Code == http.StatusOK {
				_ = json.Unmarshal(r.Body.Bytes(), &page)
			}
			items, lists[collection] = page.Items, page.Items
		}
		if len(items) == 0 {
			return ""
		}
		v, _ := items[0][field].(string)
		return v
	}

	var skipped, unresolved []string
	called := 0
	for _, op := range operations(t, doc) {
		path, real := f.pathValues(op, firstItem)
		in := call{method: op.method, path: path, cookie: f.admin}
		if op.body {
			in.body = "{}"
		}
		r := f.send(op.id, in)
		called++
		if r.Code == http.StatusNotImplemented {
			skipped = append(skipped, fmt.Sprintf("%s (%s %s, %s)", op.id, op.method, op.path, op.milestone))
		} else if op.method == http.MethodGet && !real {
			unresolved = append(unresolved, op.id)
		}
		if op.method != http.MethodGet {
			// An operation such as logout may end the administrator's
			// session; start a new one so the sweep keeps its rights.
			if me := f.s.do(call{method: http.MethodGet, path: "/api/v1/auth/me", cookie: f.admin}); me.Code != http.StatusOK {
				f.loginAdmin()
			}
		}
	}
	t.Logf("called %d operations; %d still answer 501 and are not covered yet:\n  %s",
		called, len(skipped), strings.Join(skipped, "\n  "))
	if len(unresolved) > 0 {
		t.Logf("reads without an object to address (called with an unknown id): %s", strings.Join(unresolved, ", "))
	}

	f.c.AssertClean(t, "structured log", f.s.logs.Bytes())
	f.c.AssertCleanDump(t, t.Context(), canary.Dump{DSN: f.s.db.AdminDSN})
}

// secretName is the rule of api/.spectral.yaml (onm-secret-fields-write-only)
// widened to every *_passphrase name, as CARD-M1-39 requires.
func secretName(name string) bool {
	switch name {
	case "password", "current_password", "new_password", "passphrase", "community", "private_key", "secret", "setup_token":
		return true
	}
	return strings.HasSuffix(name, "_passphrase")
}

// unsafeSecretProperties walks every schema of doc and returns the
// secret-bearing properties that are not writeOnly, and token properties that
// are neither writeOnly nor readOnly with x-onm-secret-once.
func unsafeSecretProperties(doc *openapi3.T) []string {
	var found []string
	seen := map[*openapi3.Schema]bool{}
	var walk func(where string, ref *openapi3.SchemaRef)
	walk = func(where string, ref *openapi3.SchemaRef) {
		if ref == nil || ref.Value == nil || seen[ref.Value] {
			return
		}
		s := ref.Value
		seen[s] = true
		for _, name := range slices.Sorted(maps.Keys(s.Properties)) {
			p := s.Properties[name]
			at := where + "." + name
			if p != nil && p.Value != nil {
				once, _ := p.Value.Extensions["x-onm-secret-once"].(bool)
				switch {
				case secretName(name) && !p.Value.WriteOnly:
					found = append(found, at)
				case name == "token" && !p.Value.WriteOnly && (!p.Value.ReadOnly || !once):
					found = append(found, at)
				}
			}
			walk(at, p)
		}
		walk(where+"[]", s.Items)
		if s.AdditionalProperties.Schema != nil {
			walk(where+"{}", s.AdditionalProperties.Schema)
		}
		for _, group := range [][]*openapi3.SchemaRef{s.AllOf, s.AnyOf, s.OneOf} {
			for _, sub := range group {
				walk(where, sub)
			}
		}
		walk(where+"!", s.Not)
	}
	for _, name := range slices.Sorted(maps.Keys(doc.Components.Schemas)) {
		walk(name, doc.Components.Schemas[name])
	}
	for _, path := range slices.Sorted(maps.Keys(doc.Paths.Map())) {
		for method, op := range doc.Paths.Value(path).Operations() {
			where := method + " " + path
			if op.RequestBody != nil && op.RequestBody.Value != nil {
				for _, mt := range op.RequestBody.Value.Content {
					walk(where+" request", mt.Schema)
				}
			}
			for code, resp := range op.Responses.Map() {
				if resp.Value != nil {
					for _, mt := range resp.Value.Content {
						walk(where+" "+code, mt.Schema)
					}
				}
			}
		}
	}
	return found
}

func TestSecretPropertiesAreWriteOnly(t *testing.T) {
	doc, err := spec.Load()
	if err != nil {
		t.Fatal(err)
	}
	if found := unsafeSecretProperties(doc); len(found) > 0 {
		t.Errorf("secret properties that are not writeOnly (SEC-023): %s", strings.Join(found, ", "))
	}

	// The walk itself: a copy of the contract with one secret made readable
	// and the token's secret-once marker removed must be reported.
	mutated, err := spec.Load()
	if err != nil {
		t.Fatal(err)
	}
	mutated.Components.Schemas["LoginRequest"].Value.Properties["password"].Value.WriteOnly = false
	delete(mutated.Components.Schemas["ApiTokenCreated"].Value.AllOf[1].Value.Properties["token"].Value.Extensions, "x-onm-secret-once")
	found := unsafeSecretProperties(mutated)
	for _, want := range []string{"LoginRequest.password", "ApiTokenCreated.token"} {
		if !slices.Contains(found, want) {
			t.Errorf("the walk missed %s in a mutated contract; found %v", want, found)
		}
	}
}
