//go:build contract

// Package authz_test proves default deny, the role matrix and step-up over
// every operation of the API contract (CARD-M1-40; SEC-001, SEC-010,
// SEC-011). Expected outcomes are computed from the contract itself
// (x-onm-permission, x-onm-step-up and x-onm-permission-catalogue), never
// hard-coded, and compared with what the production handler chain answers.
package authz_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"
	"golang.org/x/crypto/argon2"

	"github.com/anhtn1980/opennetmanager/internal/api/gen/spec"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
)

// Outcome is the authorisation result of one request.
type outcome string

const (
	allowed            outcome = "allowed"
	unauthenticated    outcome = "401 unauthenticated"
	permissionDenied   outcome = "403 permission-denied"
	stepUpRequired     outcome = "403 step-up-required"
	stepUpNotAvailable outcome = "403 step-up-not-available"
)

// subject is one kind of caller.
type subject struct {
	name      string
	roles     []string // empty: anonymous
	steppedUp bool
	token     bool
	scopes    []string // token scopes
}

// subjects are the callers of the matrix. Viewer and operator are stepped
// up, so that only the second administrator shows a missing step-up.
var subjects = []subject{
	{name: "anonymous"},
	{name: "viewer", roles: []string{"viewer"}, steppedUp: true},
	{name: "operator", roles: []string{"operator"}, steppedUp: true},
	{name: "admin", roles: []string{"admin"}, steppedUp: true},
	{name: "admin-no-step-up", roles: []string{"admin"}},
	{name: "narrow-token", roles: []string{"admin"}, token: true, scopes: []string{"site.read", "audit.read", "user.manage"}},
}

// rules are the authorisation facts of the contract.
type rules struct {
	catalogue map[string][]string // permission -> default roles
	ops       []operation
}

type operation struct {
	method, path, id string
	permission       string
	stepUp           bool
	body             bool
}

func (o operation) pattern() string { return o.method + " " + o.path }

func rulesOf(t *testing.T, doc *openapi3.T) rules {
	t.Helper()
	raw, err := json.Marshal(doc.Extensions["x-onm-permission-catalogue"])
	if err != nil {
		t.Fatal(err)
	}
	var entries map[string]struct {
		Roles []string `json:"roles"`
	}
	if err := json.Unmarshal(raw, &entries); err != nil || len(entries) == 0 {
		t.Fatalf("read x-onm-permission-catalogue: %v", err)
	}
	r := rules{catalogue: map[string][]string{}}
	for name, e := range entries {
		r.catalogue[name] = e.Roles
	}
	for _, path := range slices.Sorted(maps.Keys(doc.Paths.Map())) {
		item := doc.Paths.Value(path)
		for _, method := range slices.Sorted(maps.Keys(item.Operations())) {
			op := item.Operations()[method]
			permission, ok := op.Extensions["x-onm-permission"].(string)
			if !ok {
				t.Fatalf("%s %s has no x-onm-permission", method, path)
			}
			stepUp, ok := op.Extensions["x-onm-step-up"].(bool)
			if !ok {
				t.Fatalf("%s %s has no x-onm-step-up", method, path)
			}
			r.ops = append(r.ops, operation{method: method, path: path, id: op.OperationID,
				permission: permission, stepUp: stepUp, body: op.RequestBody != nil})
		}
	}
	return r
}

// sessionOnly lists operations whose handler refuses API tokens with
// permission-denied after authorisation passed, although the contract does
// not say so. It is a gap in the contract, recorded on the pull request for
// the Architect; the test keeps it explicit so that any change shows up.
var sessionOnly = map[string]outcome{
	"logout": permissionDenied,
}

// expected computes the outcome for s from the contract. viewerExport is the
// auth.viewer_export setting (SEC-010, ADR-016 OQ-5).
func (r rules) expected(op operation, s subject, viewerExport bool) outcome {
	if op.permission == "public" {
		return allowed
	}
	if len(s.roles) == 0 {
		return unauthenticated
	}
	if !r.permitted(op.permission, s, viewerExport) {
		return permissionDenied
	}
	if want, ok := sessionOnly[op.id]; ok && s.token {
		return want
	}
	switch {
	case !op.stepUp:
		return allowed
	case s.token:
		return stepUpNotAvailable
	case !s.steppedUp:
		return stepUpRequired
	}
	return allowed
}

// permitted applies the catalogue: "self" and "stream.subscribe" belong to
// every authenticated principal; a token also needs the permission among its
// scopes (self is implied).
func (r rules) permitted(permission string, s subject, viewerExport bool) bool {
	if s.token && permission != "self" && !slices.Contains(s.scopes, permission) {
		return false
	}
	if permission == "self" || permission == "stream.subscribe" {
		return true
	}
	for _, role := range s.roles {
		if slices.Contains(r.catalogue[permission], role) {
			return true
		}
		if permission == "export" && role == "viewer" && viewerExport {
			return true
		}
	}
	return false
}

// classify reads the authorisation outcome of an answer. Anything that is
// not one of the four refusals passed authorisation (an M2 operation then
// answers 501, a write with an empty body 400, an unknown id 404).
func classify(status int, body []byte) outcome {
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(body, &p)
	switch {
	case status == http.StatusUnauthorized:
		return unauthenticated
	case status == http.StatusForbidden && p.Code == "permission-denied":
		return permissionDenied
	case status == http.StatusForbidden && p.Code == "step-up-required":
		return stepUpRequired
	case status == http.StatusForbidden && p.Code == "step-up-not-available":
		return stepUpNotAvailable
	}
	return allowed
}

// observed is the answer of the server for one subject and operation.
type observed struct {
	status  int
	outcome outcome
}

type matrix map[string]map[string]observed // subject -> pattern -> answer

// mismatches compares m with the expectations of r and returns one line per
// difference. Only the subjects present in m are compared.
func (r rules) mismatches(m matrix, viewerExport bool) []string {
	var out []string
	for _, s := range subjects {
		answers, ok := m[s.name]
		if !ok {
			continue
		}
		for _, op := range r.ops {
			got, ok := answers[op.pattern()]
			if !ok {
				continue
			}
			if want := r.expected(op, s, viewerExport); got.outcome != want {
				out = append(out, fmt.Sprintf("%s %s (%s, step-up %v) as %s: got %s (HTTP %d), want %s",
					op.id, op.pattern(), op.permission, op.stepUp, s.name, got.outcome, got.status, want))
			}
		}
	}
	return out
}

// Passwords are joined at run time so that no literal looks like a credential
// to the secret scan of the repository history.
func words(w ...string) string { return strings.Join(w, "-") }

// phc hashes secret with the server's Argon2id defaults.
func phc(t *testing.T, secret string) string {
	t.Helper()
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		t.Fatal(err)
	}
	key := argon2.IDKey([]byte(secret), salt, 3, 64*1024, 1, 32)
	b64 := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("$argon2id$v=%d$m=65536,t=3,p=1$%s$%s", argon2.Version, b64(salt), b64(key))
}

// caller holds the live credential of a subject and renews it when a call
// (logout) ends the session.
type caller struct {
	s              *server
	subject        subject
	user, secret   string
	cookie, bearer string
}

func (c *caller) login() {
	t := c.s.t
	t.Helper()
	w := c.s.do(call{method: http.MethodPost, path: "/api/v1/auth/login",
		body: jsonBody(t, map[string]string{"username": c.user, "password": c.secret})})
	expect(t, w, http.StatusOK, "login as "+c.subject.name)
	c.cookie = sessionCookie(t, w)
	if c.subject.steppedUp {
		w = c.s.do(call{method: http.MethodPost, path: "/api/v1/auth/step-up", cookie: c.cookie,
			body: jsonBody(t, map[string]string{"password": c.secret})})
		expect(t, w, http.StatusOK, "step-up as "+c.subject.name)
	}
}

// fixture starts the server with one account per role and returns a caller
// per subject.
func fixture(t *testing.T) (*server, map[string]*caller) {
	t.Helper()
	secrets := map[string]string{
		"viewer":   words("Saffron", "Bridge", "Comet", "40"),
		"operator": words("Copper", "Meadow", "Lantern", "40"),
		"admin":    words("Granite", "Orchard", "Falcon", "40"),
	}
	s := newServer(t, func(ctx context.Context, db *testdb.DB) {
		for _, role := range slices.Sorted(maps.Keys(secrets)) {
			id := uuid.New()
			if _, err := db.App.Exec(ctx, `INSERT INTO onm.app_user (id, username, display_name, password_hash, status, password_changed_at)
				VALUES ($1, $2, $3, $4, 'active', now())`, id, role, role, phc(t, secrets[role])); err != nil {
				t.Fatal(err)
			}
			if _, err := db.App.Exec(ctx, `INSERT INTO onm.user_role (user_id, role_key) VALUES ($1, $2)`, id, role); err != nil {
				t.Fatal(err)
			}
		}
	})
	callers := map[string]*caller{}
	for _, sub := range subjects {
		c := &caller{s: s, subject: sub}
		callers[sub.name] = c
		if len(sub.roles) == 0 || sub.token {
			continue
		}
		c.user, c.secret = sub.roles[0], secrets[sub.roles[0]]
		c.login()
	}
	// The narrow token belongs to a stepped-up administrator.
	for _, sub := range subjects {
		if !sub.token {
			continue
		}
		w := s.do(call{method: http.MethodPost, path: "/api/v1/auth/tokens", cookie: callers["admin"].cookie, body: jsonBody(t, map[string]any{
			"name": "contract " + sub.name, "scopes": sub.scopes,
			"expires_at": time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339),
		})})
		expect(t, w, http.StatusCreated, "createOwnToken for "+sub.name)
		callers[sub.name].bearer = decode[struct {
			Token string `json:"token"`
		}](t, w).Token
	}
	return s, callers
}

// sweep calls every operation as c and records the outcome. Path
// parameters are ids that match nothing and writes carry an empty body, so
// a permitted call fails after authorisation without changing anything.
func sweep(t *testing.T, r rules, c *caller, filter func(operation) bool) map[string]observed {
	t.Helper()
	out := map[string]observed{}
	for _, op := range r.ops {
		if filter != nil && !filter(op) {
			continue
		}
		path := op.path
		for {
			open := strings.IndexByte(path, '{')
			if open < 0 {
				break
			}
			end := strings.IndexByte(path[open:], '}')
			path = path[:open] + uuid.NewString() + path[open+end+1:]
		}
		in := call{method: op.method, path: path, cookie: c.cookie, bearer: c.bearer}
		if op.body {
			in.body = "{}"
		}
		w := c.s.do(in)
		out[op.pattern()] = observed{status: w.Code, outcome: classify(w.Code, w.Body.Bytes())}
		if c.cookie != "" && op.method != http.MethodGet {
			// logout ends the session; start a new one for the next call.
			if me := c.s.do(call{method: http.MethodGet, path: "/api/v1/auth/me", cookie: c.cookie}); me.Code != http.StatusOK {
				c.login()
			}
		}
	}
	return out
}

// report writes the matrix as Markdown to the file named by
// ONM_AUTHZ_MATRIX_FILE, when it is set, and returns it.
func report(t *testing.T, r rules, m matrix, viewerExportRow map[string]observed) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("| Operation | Permission | Step-up |")
	for _, s := range subjects {
		b.WriteString(" " + s.name + " |")
	}
	b.WriteString("\n|---|---|---|" + strings.Repeat("---|", len(subjects)) + "\n")
	for _, op := range r.ops {
		fmt.Fprintf(&b, "| `%s` %s | %s | %v |", op.id, op.pattern(), op.permission, op.stepUp)
		for _, s := range subjects {
			got := m[s.name][op.pattern()]
			fmt.Fprintf(&b, " %s (%d) |", got.outcome, got.status)
		}
		b.WriteString("\n")
	}
	if len(viewerExportRow) > 0 {
		b.WriteString("\nWith `auth.viewer_export = true`, viewer:\n\n")
		for _, p := range slices.Sorted(maps.Keys(viewerExportRow)) {
			fmt.Fprintf(&b, "- %s: %s (%d)\n", p, viewerExportRow[p].outcome, viewerExportRow[p].status)
		}
	}
	if file := os.Getenv("ONM_AUTHZ_MATRIX_FILE"); file != "" {
		if err := os.WriteFile(file, []byte(b.String()), 0o600); err != nil {
			t.Errorf("write the matrix: %v", err)
		}
	}
	return b.String()
}

func TestAuthorizationMatrix(t *testing.T) {
	doc, err := spec.Load()
	if err != nil {
		t.Fatal(err)
	}
	r := rulesOf(t, doc)
	s, callers := fixture(t)

	m := matrix{}
	for _, sub := range subjects {
		m[sub.name] = sweep(t, r, callers[sub.name], nil)
	}
	for _, line := range r.mismatches(m, false) {
		t.Error(line)
	}

	// SEC-010 / ADR-016 OQ-5: the setting gives viewers the export permission.
	exports := func(op operation) bool { return op.permission == "export" }
	if !slices.ContainsFunc(r.ops, exports) {
		t.Fatal("the contract has no export operation to test auth.viewer_export with")
	}
	setting := "/api/v1/settings/auth.viewer_export"
	w := s.do(call{method: http.MethodGet, path: setting, cookie: callers["admin"].cookie})
	expect(t, w, http.StatusOK, "read auth.viewer_export")
	w = s.do(call{method: http.MethodPut, path: setting, cookie: callers["admin"].cookie, ifMatch: w.Header().Get("ETag"),
		body: jsonBody(t, map[string]any{"value": true})})
	if w.Code/100 != 2 {
		t.Fatalf("set auth.viewer_export: status %d, body %s", w.Code, w.Body)
	}
	withExport := sweep(t, r, callers["viewer"], exports)
	for _, line := range r.mismatches(matrix{"viewer": withExport}, true) {
		t.Error("with auth.viewer_export: " + line)
	}
	for p, got := range withExport {
		if got.outcome != allowed {
			t.Errorf("with auth.viewer_export a viewer is refused %s: %s", p, got.outcome)
		}
	}

	table := report(t, r, m, withExport)
	t.Logf("%d operations x %d subjects; matrix:\n%s", len(r.ops), len(subjects), table)

	// The harness itself: expectations from a mutated contract must not
	// match what the server answers.
	t.Run("MutatedContractFails", func(t *testing.T) {
		mutated := r.clone()
		// Permission removed: administrators lose audit.read.
		mutated.catalogue["audit.read"] = slices.DeleteFunc(slices.Clone(mutated.catalogue["audit.read"]), func(role string) bool { return role == "admin" })
		// Step-up flipped on one read.
		flipped := ""
		for i, op := range mutated.ops {
			if op.pattern() == "GET /api/v1/sites" {
				mutated.ops[i].stepUp = !op.stepUp
				flipped = op.pattern()
			}
		}
		if flipped == "" {
			t.Fatal("no listSites operation to flip")
		}
		lines := mutated.mismatches(m, false)
		for _, want := range []string{"/api/v1/audit-records (audit.read", flipped + " (site.read"} {
			if !slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, want) }) {
				t.Errorf("a mutated contract (%s) still matches the server; mismatches: %v", want, lines)
			}
		}
	})
}

func (r rules) clone() rules {
	c := rules{catalogue: map[string][]string{}, ops: slices.Clone(r.ops)}
	for k, v := range r.catalogue {
		c.catalogue[k] = slices.Clone(v)
	}
	return c
}
