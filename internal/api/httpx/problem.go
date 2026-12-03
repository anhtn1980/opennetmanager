package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"strconv"
	"strings"

	"github.com/anhtn1980/opennetmanager/internal/api/gen/spec"
	"github.com/anhtn1980/opennetmanager/internal/logging"
	"github.com/anhtn1980/opennetmanager/internal/redact"
)

// Header and media type names of the contract.
const (
	ContentTypeProblem  = "application/problem+json"
	HeaderCorrelationID = "X-Correlation-ID"
	// HeaderIdempotentReplayed is "true" on a stored replay (SPEC-005 D13).
	HeaderIdempotentReplayed = "Idempotent-Replayed"
)

const typePrefix = "urn:onm:problem:"

// FieldError is one entry of errors[] in a problem body.
type FieldError struct {
	// Pointer is a JSON Pointer into the body, or #/query/<name>,
	// #/path/<name> or #/header/<name> for a parameter.
	Pointer string `json:"pointer"`
	Code    string `json:"code"`
	Message string `json:"message,omitempty"`
}

// Problem is what a caller chooses about an error response; status, title and
// type come from the catalogue. It is an error, so services may return it.
type Problem struct {
	Code Code
	// Detail and the field messages are shown to the client: never put secrets,
	// SQL, file paths or the text of another error in them (SEC-018, SEC-023).
	Detail string
	Errors []FieldError
	// Extensions are extra members documented for the code, for example
	// merged_into_id. They cannot replace standard members.
	Extensions map[string]any
}

func (p *Problem) Error() string { return "problem " + string(p.Code) }

type problemType struct {
	Status      int    `json:"status"`
	Type        string `json:"type"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// Problems writes RFC 9457 problem responses from the catalogue embedded in
// the OpenAPI document (SEC-018).
type Problems struct {
	catalogue map[Code]problemType
	log       *slog.Logger
}

// NewProblems reads x-onm-problem-types from the embedded document. log should
// come from logging.New.
func NewProblems(log *slog.Logger) (*Problems, error) {
	doc, err := spec.Load()
	if err != nil {
		return nil, fmt.Errorf("httpx: load the OpenAPI document: %w", err)
	}
	raw, err := json.Marshal(doc.Extensions["x-onm-problem-types"])
	if err != nil {
		return nil, fmt.Errorf("httpx: read x-onm-problem-types: %w", err)
	}
	p := &Problems{log: log}
	if err := json.Unmarshal(raw, &p.catalogue); err != nil {
		return nil, fmt.Errorf("httpx: read x-onm-problem-types: %w", err)
	}
	for _, c := range allCodes {
		t, ok := p.catalogue[c]
		if !ok || t.Status < 400 || t.Type != typePrefix+string(c) {
			return nil, fmt.Errorf("httpx: problem code %q is missing or malformed in the catalogue", c)
		}
		// The catalogue has no title member; its description is the summary.
		if t.Title == "" {
			t.Title = strings.Join(strings.Fields(t.Description), " ")
			p.catalogue[c] = t
		}
	}
	return p, nil
}

// Write sends prob. A code outside the catalogue is logged and answered as
// internal-error.
func (p *Problems) Write(w http.ResponseWriter, r *http.Request, prob *Problem) {
	t, ok := p.catalogue[prob.Code]
	if !ok {
		p.log.ErrorContext(r.Context(), "unknown problem code", "problem_code", string(prob.Code))
		prob = &Problem{Code: CodeInternalError}
		t = p.catalogue[CodeInternalError]
	}
	body := maps.Clone(prob.Extensions)
	if body == nil {
		body = map[string]any{}
	}
	delete(body, "detail")
	delete(body, "errors")
	body["type"] = t.Type
	body["title"] = t.Title
	body["status"] = t.Status
	body["code"] = prob.Code
	body["instance"] = r.URL.EscapedPath()
	body["correlation_id"] = correlationID(w, r)
	if prob.Detail != "" {
		body["detail"] = redact.String(prob.Detail) // safety net only
	}
	if len(prob.Errors) > 0 {
		body["errors"] = prob.Errors
	}
	data, err := json.Marshal(body)
	if err != nil {
		p.log.ErrorContext(r.Context(), "problem body not encodable", "problem_code", string(prob.Code))
		p.Write(w, r, &Problem{Code: CodeInternalError})
		return
	}
	h := w.Header()
	h.Set("Content-Type", ContentTypeProblem)
	h.Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(t.Status)
	_, _ = w.Write(data)
}

// correlationID returns the id of the request (SPEC-005 D15) and puts it on the
// response. The transport layer sets it; one is generated if it did not.
func correlationID(w http.ResponseWriter, r *http.Request) string {
	id := logging.CorrelationID(r.Context())
	if id == "" {
		id = w.Header().Get(HeaderCorrelationID)
	}
	if id == "" {
		id = logging.NewID()
	}
	w.Header().Set(HeaderCorrelationID, id)
	return id
}

// Fail answers a handler error; use it as ResponseErrorHandlerFunc. A *Problem
// in the chain is written as is. Anything else is logged and answered as
// internal-error without any of its text.
func (p *Problems) Fail(w http.ResponseWriter, r *http.Request, err error) {
	var prob *Problem
	if errors.As(err, &prob) {
		p.Write(w, r, prob)
		return
	}
	ctx := r.Context()
	if logging.CorrelationID(ctx) == "" {
		ctx = logging.WithCorrelationID(ctx, correlationID(w, r))
		r = r.WithContext(ctx)
	}
	// An error text may quote the body, so it is logged only for an operation
	// known to carry no secrets (SEC-023).
	attrs := []any{"error_type", fmt.Sprintf("%T", err)}
	if op := operationFrom(ctx); op != nil && !op.secret && err != nil {
		attrs = append(attrs, "error", redact.String(err.Error()))
	}
	p.log.ErrorContext(ctx, "request failed", attrs...)
	p.Write(w, r, &Problem{Code: CodeInternalError})
}

// BindError answers a failure to bind parameters or decode a body in the
// generated code; use it as RequestErrorHandlerFunc and ErrorHandlerFunc. The
// error text quotes the request, so it is neither sent nor logged.
func (p *Problems) BindError(w http.ResponseWriter, r *http.Request, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		p.Write(w, r, &Problem{Code: CodePayloadTooLarge})
		return
	}
	p.Write(w, r, &Problem{Code: CodeInvalidRequest})
}
