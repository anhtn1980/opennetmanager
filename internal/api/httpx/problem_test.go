package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/anhtn1980/opennetmanager/internal/api/gen/spec"
	"github.com/anhtn1980/opennetmanager/internal/logging"
)

func newProblems(t *testing.T) (*Problems, *bytes.Buffer) {
	t.Helper()
	logs := &bytes.Buffer{}
	p, err := NewProblems(logging.New(logs, logging.Options{}))
	if err != nil {
		t.Fatal(err)
	}
	return p, logs
}

type problemBody struct {
	Type          string       `json:"type"`
	Title         string       `json:"title"`
	Status        int          `json:"status"`
	Code          Code         `json:"code"`
	Detail        string       `json:"detail"`
	Instance      string       `json:"instance"`
	CorrelationID string       `json:"correlation_id"`
	Errors        []FieldError `json:"errors"`
	MergedInto    string       `json:"merged_into_id"`
}

func decodeProblem(t *testing.T, w *httptest.ResponseRecorder) problemBody {
	t.Helper()
	if got := w.Header().Get("Content-Type"); got != ContentTypeProblem {
		t.Fatalf("Content-Type = %q, body %s", got, w.Body)
	}
	var b problemBody
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	if b.Status != w.Code {
		t.Errorf("status member %d, response %d", b.Status, w.Code)
	}
	return b
}

func TestProblemPerCode(t *testing.T) {
	p, _ := newProblems(t)
	want := map[Code]int{
		"invalid-request": 400, "validation-failed": 422, "unauthenticated": 401, "permission-denied": 403,
		"step-up-required": 403, "step-up-not-available": 403, "csrf-check-failed": 403, "not-found": 404,
		"device-merged": 409, "conflict": 409, "undo-blocked": 409, "demote-blocked": 409,
		"candidate-not-open": 409, "idempotency-key-in-use": 409, "idempotency-key-mismatch": 422,
		"precondition-failed": 412, "precondition-required": 428, "payload-too-large": 413,
		"unsupported-media-type": 415, "scope-limit-exceeded": 422, "scope-range-denied": 422,
		"attestation-required": 422, "target-out-of-scope": 422, "scope-disabled": 422,
		"setup-completed": 410, "setup-token-invalid": 403, "login-failed": 401, "password-policy": 422,
		"last-admin": 409, "rate-limited": 429, "job-not-cancellable": 409, "service-unavailable": 503,
		"internal-error": 500,
	}
	if len(want) != len(allCodes) {
		t.Fatalf("table has %d codes, package %d", len(want), len(allCodes))
	}
	for _, code := range allCodes {
		t.Run(string(code), func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, "/api/v1/sites?q=x", nil)
			r = r.WithContext(logging.WithCorrelationID(r.Context(), "corr-1"))
			p.Write(w, r, &Problem{Code: code})
			b := decodeProblem(t, w)
			if w.Code != want[code] || b.Code != code || b.Type != "urn:onm:problem:"+string(code) {
				t.Errorf("got %d %s %s", w.Code, b.Code, b.Type)
			}
			if b.Title == "" || strings.Contains(b.Title, "\n") {
				t.Errorf("title = %q", b.Title)
			}
			if b.CorrelationID != "corr-1" || w.Header().Get(HeaderCorrelationID) != "corr-1" {
				t.Errorf("correlation id = %q", b.CorrelationID)
			}
			if b.Instance != "/api/v1/sites" {
				t.Errorf("instance = %q", b.Instance)
			}
		})
	}
}

func TestProblemMembers(t *testing.T) {
	p, _ := newProblems(t)
	w := httptest.NewRecorder()
	p.Write(w, httptest.NewRequest(http.MethodPost, "/x", nil), &Problem{
		Code: CodeDeviceMerged, Detail: "password=hunter2",
		Errors:     []FieldError{{Pointer: "/name", Code: "required"}},
		Extensions: map[string]any{"merged_into_id": "abc", "status": 200, "type": "x", "errors": 1, "detail": "y"},
	})
	b := decodeProblem(t, w)
	if b.MergedInto != "abc" || b.Status != 409 || b.Type != typePrefix+"device-merged" || len(b.Errors) != 1 {
		t.Errorf("body = %+v", b)
	}
	if strings.Contains(w.Body.String(), "hunter2") {
		t.Errorf("detail not redacted: %s", w.Body)
	}
	if len(b.CorrelationID) != 32 {
		t.Errorf("no correlation id generated: %q", b.CorrelationID)
	}
}

func TestUnknownCodeAndUnencodableExtension(t *testing.T) {
	p, logs := newProblems(t)
	for _, prob := range []*Problem{{Code: "no-such-code", Detail: "d"}, {Code: CodeConflict, Extensions: map[string]any{"x": func() {}}}} {
		w := httptest.NewRecorder()
		p.Write(w, httptest.NewRequest(http.MethodGet, "/x", nil), prob)
		if b := decodeProblem(t, w); b.Code != CodeInternalError || b.Detail != "" {
			t.Errorf("body = %+v", b)
		}
	}
	if !strings.Contains(logs.String(), "unknown problem code") {
		t.Errorf("logs = %s", logs)
	}
}

// SEC-018: no SQL, paths or error strings reach the client.
func TestFail(t *testing.T) {
	p, logs := newProblems(t)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/x", nil)
	p.Fail(w, r, errors.New(`SELECT * FROM app_user: open C:\secret\file`))
	b := decodeProblem(t, w)
	if b.Code != CodeInternalError || strings.Contains(w.Body.String(), "SELECT") || strings.Contains(w.Body.String(), "secret") {
		t.Errorf("body = %s", w.Body)
	}
	// Outside the validator the operation is unknown, so the text is not logged.
	if strings.Contains(logs.String(), "SELECT") || !strings.Contains(logs.String(), b.CorrelationID) {
		t.Errorf("logs = %s", logs)
	}

	w = httptest.NewRecorder()
	p.Fail(w, r, fmt.Errorf("wrapped: %w", &Problem{Code: CodeLastAdmin}))
	if b := decodeProblem(t, w); b.Code != CodeLastAdmin {
		t.Errorf("code = %s", b.Code)
	}
}

func TestBindError(t *testing.T) {
	p, logs := newProblems(t)
	for err, want := range map[error]Code{
		errors.New("can't decode JSON body: hunter2"): CodeInvalidRequest,
		fmt.Errorf("read: %w", &http.MaxBytesError{}): CodePayloadTooLarge,
	} {
		w := httptest.NewRecorder()
		p.BindError(w, httptest.NewRequest(http.MethodPost, "/x", nil), err)
		if b := decodeProblem(t, w); b.Code != want || strings.Contains(w.Body.String(), "hunter2") {
			t.Errorf("body = %s", w.Body)
		}
	}
	if logs.Len() != 0 {
		t.Errorf("logs = %s", logs)
	}
}

func TestCodesMatchTheContract(t *testing.T) {
	doc, err := spec.Load()
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for code := range doc.Extensions["x-onm-problem-types"].(map[string]any) {
		want = append(want, code)
	}
	var enum []string
	for _, v := range doc.Components.Schemas["Problem"].Value.Properties["code"].Value.Enum {
		enum = append(enum, v.(string))
	}
	var have []string
	for _, c := range allCodes {
		have = append(have, string(c))
	}
	slices.Sort(want)
	slices.Sort(enum)
	slices.Sort(have)
	if !slices.Equal(have, want) {
		t.Errorf("constants differ from x-onm-problem-types:\n%v\n%v", have, want)
	}
	if !slices.Equal(enum, want) {
		t.Errorf("Problem.code enum differs from x-onm-problem-types:\n%v\n%v", enum, want)
	}
}

// Every problem code written out in the repository's sources must be in the
// catalogue. Typed constants are covered by TestCodesMatchTheContract; this
// finds literals.
func TestRepositoryCodesAreInTheCatalogue(t *testing.T) {
	p, _ := newProblems(t)
	root := filepath.Join("..", "..", "..")
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatal(err)
	}
	literal := regexp.MustCompile(`(?:urn:onm:problem:|\bhttpx\.Code\(")([a-z][a-z0-9-]*)`)
	scanned := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if path != root && (strings.HasPrefix(name, ".") || name == "node_modules" || name == "bin" || name == "dist") {
				return filepath.SkipDir
			}
			return nil
		}
		ext := filepath.Ext(name)
		if ext != ".go" && ext != ".ts" && ext != ".tsx" || strings.HasSuffix(name, "_test.go") || strings.Contains(name, ".test.") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		scanned++
		for _, m := range literal.FindAllStringSubmatch(string(data), -1) {
			if _, ok := p.catalogue[Code(m[1])]; !ok {
				t.Errorf("%s uses problem code %q, which is not in the catalogue", path, m[1])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if scanned < 20 {
		t.Fatalf("only %d files scanned", scanned)
	}
}
