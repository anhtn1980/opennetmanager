package app

import (
	"fmt"
	"net/http"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/anhtn1980/opennetmanager/internal/api/gen/spec"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
	"github.com/anhtn1980/opennetmanager/internal/api/idempotency"
	"github.com/anhtn1980/opennetmanager/internal/api/idempotency/store"
)

func init() {
	RegisterMiddleware(Idempotency, "idempotency", newIdempotency)
}

// newIdempotency stores and replays POST responses for the Idempotency-Key
// header, after authorisation and validation and before the handler
// (SPEC-005 §3.2, D13).
func newIdempotency(deps Deps) (Middleware, error) {
	applies, err := idempotentOperations()
	if err != nil {
		return nil, err
	}
	problems, err := httpx.NewProblems(deps.Logger)
	if err != nil {
		return nil, err
	}
	opts := idempotency.Options{
		Store:    store.New(deps.App, store.Options{}),
		Problems: problems,
		Logger:   deps.Logger,
		Principal: func(r *http.Request) (string, bool) {
			p, ok := AuthenticatedPrincipal(r)
			if !ok {
				return "", false
			}
			if p.IsToken {
				return "token:" + p.TokenID.String(), true
			}
			return "user:" + p.UserID.String(), true
		},
		Applies: func(r *http.Request) bool {
			op, ok := RequestOperation(r)
			return ok && applies[op.Pattern]
		},
	}
	return opts.Middleware, nil
}

// idempotentOperations returns the patterns of the operations that declare the
// Idempotency-Key header and whose responses may be stored. An operation that
// returns a secret once (x-onm-secret-once, only createOwnToken) is left out
// until OQ-M1-03 is answered, so the secret never reaches the table (SEC-023).
func idempotentOperations() (map[string]bool, error) {
	doc, err := spec.Load()
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool)
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			if op.Parameters.GetByInAndName(openapi3.ParameterInHeader, idempotency.Header) == nil {
				continue
			}
			if method != http.MethodPost {
				return nil, fmt.Errorf("app: %s declares %s on %s", op.OperationID, idempotency.Header, method)
			}
			if secretOnce(op) {
				continue
			}
			out[method+" "+path] = true
		}
	}
	return out, nil
}

// secretOnce reports whether any response schema of op carries
// x-onm-secret-once.
func secretOnce(op *openapi3.Operation) bool {
	seen := make(map[*openapi3.Schema]bool)
	for _, resp := range op.Responses.Map() {
		if resp.Value == nil {
			continue
		}
		for _, media := range resp.Value.Content {
			if media.Schema != nil && schemaHasSecretOnce(media.Schema, seen) {
				return true
			}
		}
	}
	return false
}

func schemaHasSecretOnce(ref *openapi3.SchemaRef, seen map[*openapi3.Schema]bool) bool {
	if ref == nil || ref.Value == nil || seen[ref.Value] {
		return false
	}
	s := ref.Value
	seen[s] = true
	if v, _ := s.Extensions["x-onm-secret-once"].(bool); v {
		return true
	}
	for _, group := range []openapi3.SchemaRefs{s.AllOf, s.AnyOf, s.OneOf} {
		for _, sub := range group {
			if schemaHasSecretOnce(sub, seen) {
				return true
			}
		}
	}
	for _, prop := range s.Properties {
		if schemaHasSecretOnce(prop, seen) {
			return true
		}
	}
	if schemaHasSecretOnce(s.Items, seen) || schemaHasSecretOnce(s.Not, seen) {
		return true
	}
	if s.AdditionalProperties.Schema != nil {
		return schemaHasSecretOnce(s.AdditionalProperties.Schema, seen)
	}
	return false
}
