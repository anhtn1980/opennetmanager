package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/anhtn1980/opennetmanager/internal/api/gen/spec"
	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
)

// DefaultMaxBodyBytes is the body limit of SEC-018.
const DefaultMaxBodyBytes = 1 << 20

// ValidatorOptions configures NewValidator.
type ValidatorOptions struct {
	// ValidateResponses buffers every response and replaces one that does not
	// match the contract with internal-error. For tests and CI only.
	ValidateResponses bool
	// MaxBodyBytes bounds what is read for validation; 0 means
	// DefaultMaxBodyBytes. A smaller limit set earlier in the chain applies.
	MaxBodyBytes int64
	// DeferIfMatch moves the missing-header check to RequireIfMatch so that
	// application wiring can run idempotency replay before preconditions.
	DeferIfMatch bool
}

// Validator validates requests against the embedded OpenAPI document.
type Validator struct {
	problems *Problems
	opts     ValidatorOptions
	mux      *http.ServeMux
	ops      map[string]*operation // by ServeMux pattern
}

type operation struct {
	route routers.Route
	// secret is set when the body schema has writeOnly members. names holds
	// every property name the schema declares, arrays those that are arrays
	// ("" for the body itself).
	secret  bool
	names   map[string]bool
	arrays  map[string]bool
	ifMatch bool // If-Match is a required parameter
	stream  bool // an event stream, never buffered
}

type operationKey struct{}

func operationFrom(ctx context.Context) *operation {
	op, _ := ctx.Value(operationKey{}).(*operation)
	return op
}

// NewValidator indexes the operations of the embedded document.
func NewValidator(p *Problems, opts ValidatorOptions) (*Validator, error) {
	doc, err := spec.Load()
	if err != nil {
		return nil, fmt.Errorf("httpx: load the OpenAPI document: %w", err)
	}
	if opts.MaxBodyBytes <= 0 {
		opts.MaxBodyBytes = DefaultMaxBodyBytes
	}
	v := &Validator{problems: p, opts: opts, mux: http.NewServeMux(), ops: map[string]*operation{}}
	for route, item := range doc.Paths.Map() {
		for method, o := range item.Operations() {
			op := &operation{
				route:  routers.Route{Spec: doc, Path: route, PathItem: item, Method: method, Operation: o},
				names:  map[string]bool{},
				arrays: map[string]bool{},
			}
			if o.RequestBody != nil {
				for _, media := range o.RequestBody.Value.Content {
					markArray(media.Schema, "", op)
					scanSchema(media.Schema, op, map[*openapi3.Schema]bool{})
				}
			}
			for _, ref := range o.Parameters {
				if ref.Value.In == openapi3.ParameterInHeader && ref.Value.Name == headerIfMatch && ref.Value.Required {
					op.ifMatch = true
				}
			}
			for _, res := range o.Responses.Map() {
				if res.Value.Content["text/event-stream"] != nil {
					op.stream = true
				}
			}
			pattern := method + " " + route
			v.ops[pattern] = op
			v.mux.Handle(pattern, http.NotFoundHandler()) // used for matching only
		}
	}
	return v, nil
}

// scanSchema records property names and writeOnly members below ref.
func scanSchema(ref *openapi3.SchemaRef, op *operation, seen map[*openapi3.Schema]bool) {
	if ref == nil || ref.Value == nil || seen[ref.Value] {
		return
	}
	s := ref.Value
	seen[s] = true
	op.secret = op.secret || s.WriteOnly
	for name, property := range s.Properties {
		op.names[name] = true
		markArray(property, name, op)
		scanSchema(property, op, seen)
	}
	for _, list := range []openapi3.SchemaRefs{s.AllOf, s.AnyOf, s.OneOf} {
		for _, sub := range list {
			scanSchema(sub, op, seen)
		}
	}
	scanSchema(s.Items, op, seen)
	scanSchema(s.AdditionalProperties.Schema, op, seen)
}

func markArray(ref *openapi3.SchemaRef, name string, op *operation) {
	if ref != nil && ref.Value != nil && (ref.Value.Items != nil || ref.Value.Type.Includes(openapi3.TypeArray)) {
		op.arrays[name] = true
	}
}

// match finds the operation of r and its path parameters.
func (v *Validator) match(r *http.Request) (*operation, map[string]string) {
	if p := r.URL.Path; p == "" || path.Clean(p) != p {
		return nil, nil
	}
	_, pattern := v.mux.Handler(r)
	op := v.ops[pattern]
	if op == nil {
		return nil, nil
	}
	want := strings.Split(op.route.Path, "/")
	got := strings.Split(r.URL.EscapedPath(), "/")
	if len(want) != len(got) {
		return nil, nil
	}
	params := map[string]string{}
	for i, segment := range want {
		value, err := url.PathUnescape(got[i])
		if err != nil {
			return nil, nil
		}
		if name, ok := strings.CutPrefix(segment, "{"); ok {
			params[strings.TrimSuffix(name, "}")] = value
		} else if value != segment {
			return nil, nil
		}
	}
	return op, params
}

// Middleware validates every request before next sees it (SEC-018). A request
// that matches no operation of the contract is answered with not-found.
// Parameter and syntax failures are invalid-request, body schema failures
// validation-failed (SPEC-005 §3.5).
func (v *Validator) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		op, pathParams := v.match(r)
		if op == nil {
			v.problems.Write(w, r, &Problem{Code: CodeNotFound})
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), operationKey{}, op))
		input, prob := v.validateRequest(w, r, op, pathParams)
		if prob != nil {
			v.problems.Write(w, r, prob)
			return
		}
		if !v.opts.ValidateResponses || op.stream {
			next.ServeHTTP(w, r)
			return
		}
		v.checkResponse(w, r, next, input)
	})
}

// validateRequest checks r. It may normalise r's query and replaces r's body
// with a buffered copy.
func (v *Validator) validateRequest(w http.ResponseWriter, r *http.Request, op *operation, pathParams map[string]string) (*openapi3filter.RequestValidationInput, *Problem) {
	if prob := checkQuery(r, op); prob != nil {
		return nil, prob
	}
	var body []byte
	if r.Body != nil && r.Body != http.NoBody {
		var err error
		body, err = io.ReadAll(http.MaxBytesReader(w, r.Body, v.opts.MaxBodyBytes))
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return nil, &Problem{Code: CodePayloadTooLarge}
		} else if err != nil {
			return nil, &Problem{Code: CodeInvalidRequest, Detail: "The request body could not be read."}
		}
	}
	setBody(r, body)

	check := r.Clone(r.Context())
	setBody(check, body)
	if len(body) > 0 {
		declared := op.route.Operation.RequestBody
		if declared == nil {
			return nil, &Problem{Code: CodeInvalidRequest, Detail: "This operation takes no request body."}
		}
		mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		charset := params["charset"]
		if err != nil || declared.Value.Content[mediaType] == nil || charset != "" && !strings.EqualFold(charset, "utf-8") {
			return nil, &Problem{Code: CodeUnsupportedMediaType}
		}
		if !wellFormed(body) {
			return nil, &Problem{Code: CodeInvalidRequest, Detail: "The body is not a single well-formed UTF-8 JSON value with unique member names."}
		}
		check.Header.Set("Content-Type", mediaType)
	}

	input := &openapi3filter.RequestValidationInput{
		Request:    check,
		PathParams: pathParams,
		Route:      &op.route,
		Options: &openapi3filter.Options{
			MultiError: true,
			// Writing defaults back would change what a merge patch means.
			SkipSettingDefaults: true,
			// Authentication is a separate step of the chain.
			AuthenticationFunc:      openapi3filter.NoopAuthenticationFunc,
			SchemaValidationOptions: schemaOptions(),
		},
	}
	if err := openapi3filter.ValidateRequest(r.Context(), input); err != nil {
		if prob := requestProblem(err, op); prob != nil {
			return nil, prob
		}
	}
	if !v.opts.DeferIfMatch && missingIfMatch(r, op) {
		return nil, &Problem{Code: CodePreconditionRequired}
	}
	return input, nil
}

// RequireIfMatch enforces the presence check for a request already validated
// by Middleware. Resource handlers still compare the supplied tag to state.
func (v *Validator) RequireIfMatch(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		op := operationFrom(r.Context())
		if op == nil {
			v.problems.Write(w, r, &Problem{Code: CodeInternalError})
			return
		}
		if missingIfMatch(r, op) {
			v.problems.Write(w, r, &Problem{Code: CodePreconditionRequired})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func missingIfMatch(r *http.Request, op *operation) bool {
	return op.ifMatch && r.Header.Get(headerIfMatch) == ""
}

func setBody(r *http.Request, body []byte) {
	r.ContentLength = int64(len(body))
	if len(body) == 0 {
		r.Body, r.GetBody = http.NoBody, nil
		return
	}
	r.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }
	r.Body, _ = r.GetBody() // never fails
}

// checkQuery refuses unknown and ambiguously repeated query parameters. The
// repeated form of a comma-separated list is joined, so that every value is
// validated and bound.
func checkQuery(r *http.Request, op *operation) *Problem {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return &Problem{Code: CodeInvalidRequest, Detail: "The query string is malformed."}
	}
	var fields []FieldError
	joined := false
	for name, values := range query {
		param := op.route.Operation.Parameters.GetByInAndName(openapi3.ParameterInQuery, name)
		if param == nil {
			fields = append(fields, parameterError("query", name, "unknown_parameter"))
			continue
		}
		if len(values) < 2 {
			continue
		}
		method, err := param.SerializationMethod()
		switch {
		case err != nil || param.Schema == nil || !param.Schema.Value.Type.Includes(openapi3.TypeArray):
			fields = append(fields, parameterError("query", name, "repeated"))
		case !method.Explode:
			query.Set(name, strings.Join(values, ","))
			joined = true
		}
	}
	if len(fields) > 0 {
		return &Problem{Code: CodeInvalidRequest, Errors: sortFields(fields)}
	}
	if joined {
		u := *r.URL
		u.RawQuery = query.Encode()
		r.URL = &u
	}
	return nil
}

// hasLoneSurrogate reports whether valid JSON has a \u escape of a surrogate
// that is not half of a pair. Decoders silently replace it with U+FFFD.
func hasLoneSurrogate(data []byte) bool {
	escaped := func(i int) rune {
		if i+6 > len(data) || data[i] != '\\' || data[i+1] != 'u' {
			return -1
		}
		n, err := strconv.ParseUint(string(data[i+2:i+6]), 16, 16)
		if err != nil {
			return -1
		}
		return rune(n)
	}
	// In valid JSON a backslash only starts an escape inside a string.
	for i := 0; i < len(data); i++ {
		if data[i] != '\\' {
			continue
		}
		r := escaped(i)
		if !utf16.IsSurrogate(r) {
			i++ // the escaped character
			continue
		}
		if utf16.DecodeRune(r, escaped(i+6)) == unicode.ReplacementChar {
			return true
		}
		i += 11 // both escapes
	}
	return false
}

// wellFormed reports whether data is exactly one JSON value, in text a decoder
// keeps as sent, whose objects have no repeated member.
func wellFormed(data []byte) bool {
	if !utf8.Valid(data) || !json.Valid(data) || hasLoneSurrogate(data) {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	type frame struct {
		names    map[string]bool // nil for an array
		wantName bool            // the next string is a member name
	}
	var stack []*frame
	for {
		tok, err := dec.Token()
		if err != nil {
			return errors.Is(err, io.EOF)
		}
		if n := len(stack); n > 0 && stack[n-1].wantName {
			if name, ok := tok.(string); ok {
				if stack[n-1].names[name] {
					return false
				}
				stack[n-1].names[name], stack[n-1].wantName = true, false
				continue
			}
		}
		switch tok {
		case json.Delim('{'):
			stack = append(stack, &frame{names: map[string]bool{}, wantName: true})
			continue
		case json.Delim('['):
			stack = append(stack, &frame{})
			continue
		case json.Delim('}'), json.Delim(']'):
			stack = stack[:len(stack)-1]
		}
		// A value ended: an enclosing object expects a name or its end.
		if n := len(stack); n > 0 && stack[n-1].names != nil {
			stack[n-1].wantName = true
		}
	}
}
