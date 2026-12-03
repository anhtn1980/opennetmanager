package httpx

import (
	"bytes"
	"errors"
	"io"
	"maps"
	"net/http"

	"github.com/getkin/kin-openapi/openapi3filter"
)

type recorder struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *recorder) Header() http.Header { return r.header }

func (r *recorder) WriteHeader(status int) {
	if r.status == 0 && status >= http.StatusOK {
		r.status = status
	}
}

func (r *recorder) Write(p []byte) (int, error) {
	r.WriteHeader(http.StatusOK)
	return r.body.Write(p)
}

// checkResponse runs next into a buffer and forwards the response only if its
// status, headers and body match the contract.
func (v *Validator) checkResponse(w http.ResponseWriter, r *http.Request, next http.Handler, input *openapi3filter.RequestValidationInput) {
	rec := &recorder{header: w.Header().Clone()}
	next.ServeHTTP(rec, r)
	rec.WriteHeader(http.StatusOK)

	check := &openapi3filter.ResponseValidationInput{
		RequestValidationInput: input,
		Status:                 rec.status,
		Header:                 rec.header,
		Body:                   io.NopCloser(bytes.NewReader(rec.body.Bytes())),
		Options: &openapi3filter.Options{
			IncludeResponseStatus:   true,
			MultiError:              true,
			SchemaValidationOptions: schemaOptions(),
		},
	}
	if err := openapi3filter.ValidateResponse(r.Context(), check); err != nil {
		op := operationFrom(r.Context())
		reason := "invalid response"
		var fields []FieldError
		var re *openapi3filter.ResponseError
		if errors.As(err, &re) {
			reason = re.Reason
			fields = sortFields(schemaFields(re.Err, op))
		}
		// Neither the body nor the library's error text is logged (SEC-023).
		v.problems.log.ErrorContext(r.Context(), "response does not match the contract",
			"operation_id", op.route.Operation.OperationID, "status", rec.status,
			"reason", reason, "fields", fields)
		v.problems.Write(w, r, &Problem{Code: CodeInternalError})
		return
	}
	clear(w.Header())
	maps.Copy(w.Header(), rec.header)
	w.WriteHeader(rec.status)
	_, _ = w.Write(rec.body.Bytes())
}
