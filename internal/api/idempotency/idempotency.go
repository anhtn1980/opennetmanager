// Package idempotency makes retried POST requests safe (SPEC-005 D13). The
// first response for a principal and an Idempotency-Key is stored for 24 h and
// replayed for the same request; the same key with a different request is
// refused with 422 idempotency-key-mismatch, and a key whose first request is
// still running with 409 idempotency-key-in-use.
//
// Only successful (2xx) responses with a JSON body, or without a body, are
// stored. Any other outcome releases the key, so a client can retry a request
// that failed. Stored bodies pass through internal/redact first, and the
// composition root leaves out the operations that return a secret once
// (SEC-023).
package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
	"github.com/anhtn1980/opennetmanager/internal/api/idempotency/store"
	"github.com/anhtn1980/opennetmanager/internal/redact"
)

const (
	// Header is the request header that carries the key.
	Header = "Idempotency-Key"
	// ReplayedHeader marks a replayed response.
	ReplayedHeader = "Idempotent-Replayed"
	// MaxKeyLength is the longest key accepted (SPEC-001 §4.1).
	MaxKeyLength = 128
)

// Store is the storage the middleware needs; *store.Store implements it.
type Store interface {
	Begin(ctx context.Context, principal, key string, hash []byte, now time.Time) (store.Entry, bool, error)
	Finish(ctx context.Context, principal, key string, claimedAt time.Time, status int, body []byte) error
	Abandon(ctx context.Context, principal, key string, claimedAt time.Time) error
}

// Options wire the middleware to the application.
type Options struct {
	Store    Store
	Problems *httpx.Problems
	Logger   *slog.Logger
	// Principal returns the scope of the key: "user:<id>" or "token:<id>".
	// Requests without a principal are passed through unchanged.
	Principal func(*http.Request) (string, bool)
	// Applies reports whether the operation of the request takes the header
	// and may have its response stored.
	Applies func(*http.Request) bool
	Now     func() time.Time
}

// Middleware returns the chain stage.
func (o Options) Middleware(next http.Handler) http.Handler {
	now := o.Now
	if now == nil {
		now = time.Now
	}
	logger := o.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get(Header)
		if r.Method != http.MethodPost || key == "" || (o.Applies != nil && !o.Applies(r)) {
			next.ServeHTTP(w, r)
			return
		}
		principal, ok := o.Principal(r)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		if len(key) > MaxKeyLength {
			o.Problems.Write(w, r, &httpx.Problem{Code: httpx.CodeInvalidRequest,
				Detail: "The Idempotency-Key header has more than 128 characters."})
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			o.Problems.Write(w, r, &httpx.Problem{Code: httpx.CodeInvalidRequest, Detail: "The request body could not be read."})
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		hash := RequestHash(r.Method, r.URL.Path, body)

		entry, claimed, err := o.Store.Begin(r.Context(), principal, key, hash, now())
		if err != nil {
			o.Problems.Fail(w, r, err)
			return
		}
		if !claimed {
			switch {
			case !bytes.Equal(entry.RequestHash, hash):
				o.Problems.Write(w, r, &httpx.Problem{Code: httpx.CodeIdempotencyKeyMismatch})
			case entry.Status == store.Pending:
				o.Problems.Write(w, r, &httpx.Problem{Code: httpx.CodeIdempotencyKeyInUse})
			default:
				replay(w, entry)
			}
			return
		}
		o.run(w, r, next, principal, key, entry.ClaimedAt, logger)
	})
}

// run executes the request that owns the key and keeps its outcome.
func (o Options) run(w http.ResponseWriter, r *http.Request, next http.Handler, principal, key string, claimedAt time.Time, logger *slog.Logger) {
	// The outcome is written even when the client has gone.
	ctx := context.WithoutCancel(r.Context())
	rec := &recorder{ResponseWriter: w}
	kept := false
	defer func() {
		if kept {
			return
		}
		if err := o.Store.Abandon(ctx, principal, key, claimedAt); err != nil {
			logger.WarnContext(ctx, "idempotency key not released", "error", err)
		}
	}()
	next.ServeHTTP(rec, r)

	stored, ok := storable(rec)
	if !ok {
		return
	}
	// The request has succeeded, so the key is not released even when its
	// response cannot be stored: a retry then waits for the lease instead of
	// running the request a second time.
	kept = true
	if err := o.Store.Finish(ctx, principal, key, claimedAt, rec.status(), stored); err != nil {
		logger.WarnContext(ctx, "idempotency response not stored", "error", err)
	}
}

// storable returns the body to keep, redacted, and whether the response may be
// kept at all.
func storable(rec *recorder) ([]byte, bool) {
	if status := rec.status(); status < 200 || status > 299 {
		return nil, false
	}
	if rec.body.Len() == 0 {
		return nil, true
	}
	redacted, err := redact.RedactJSON(rec.body.Bytes())
	if err != nil {
		return nil, false
	}
	return redacted, true
}

func replay(w http.ResponseWriter, entry store.Entry) {
	h := w.Header()
	h.Set(ReplayedHeader, "true")
	h.Set("Cache-Control", "no-store")
	if entry.Response != nil {
		h.Set("Content-Type", "application/json")
		h.Set("Content-Length", strconv.Itoa(len(entry.Response)))
	}
	w.WriteHeader(entry.Status)
	if entry.Response != nil {
		_, _ = w.Write(entry.Response)
	}
}

// RequestHash is the SHA-256 of the method, the path and the canonical body:
// a JSON body is compared by its value, so key order and white space do not
// matter. Any other body is compared byte for byte.
func RequestHash(method, path string, body []byte) []byte {
	h := sha256.New()
	_, _ = io.WriteString(h, method+"\n"+path+"\n")
	_, _ = h.Write(canonical(body))
	return h.Sum(nil)
}

func canonical(body []byte) []byte {
	if len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil || dec.More() {
		return body
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	// Maps are encoded with sorted keys.
	if err := enc.Encode(v); err != nil {
		return body
	}
	return buf.Bytes()
}

// recorder passes the response through and keeps a copy of it.
type recorder struct {
	http.ResponseWriter
	code int
	body bytes.Buffer
}

func (r *recorder) WriteHeader(code int) {
	if r.code == 0 {
		r.code = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(p []byte) (int, error) {
	if r.code == 0 {
		r.code = http.StatusOK
	}
	r.body.Write(p)
	return r.ResponseWriter.Write(p)
}

func (r *recorder) status() int {
	if r.code == 0 {
		return http.StatusOK
	}
	return r.code
}

func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
