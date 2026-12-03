// Package httpx holds the HTTP building blocks every API handler uses, driven
// by the embedded OpenAPI document (SPEC-005): the RFC 9457 problem writer
// (SEC-018), request and response validation (SEC-018, SEC-023), the CSRF
// check (SEC-005), list cursors, limit parsing and ETag preconditions.
//
// # Order in the request chain (SPEC-005 §3.2)
//
//	... body limit → authenticate → Problems.CSRF → authorize → step-up
//	→ Validator.Middleware → idempotency → handler
//
// Validator.Middleware answers 428 for a missing required If-Match itself, so
// that the generated parameter binding never sees one; the comparison with the
// current entity tag (412) is done by the handler with CheckIfMatch.
//
// # Wiring the generated server
//
//	gen.NewStrictHandlerWithOptions(h, nil, gen.StrictHTTPServerOptions{
//		RequestErrorHandlerFunc:  problems.BindError,
//		ResponseErrorHandlerFunc: problems.Fail,
//	})
//	gen.HandlerWithOptions(si, gen.StdHTTPServerOptions{ErrorHandlerFunc: problems.BindError})
//
// Handlers return a *Problem (possibly wrapped) to choose the answer; any other
// error becomes internal-error.
//
// # Secrets
//
// The validator never puts a request or response value into a problem body or
// a log record: field errors carry only member names, keyword codes and
// messages built from the contract. For operations whose body schema has
// writeOnly members, pointers stop at the first name the schema does not
// declare, and the text of handler errors is not logged.
package httpx
