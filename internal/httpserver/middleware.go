package httpserver

import (
	"errors"
	"io"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/logging"
)

// HeaderCorrelationID carries the correlation id (SPEC-005 D15).
const HeaderCorrelationID = "X-Correlation-ID"

const (
	contentSecurityPolicy = "default-src 'self'; frame-ancestors 'none'"
	hsts                  = "max-age=31536000"
	// maxCorrelationIDLen is the maxLength of the CorrelationId header.
	maxCorrelationIDLen = 64
)

// Route labels of the access log for requests without an API route template.
const (
	routeUI        = "ui"
	routeRedirect  = "redirect"
	routeUnmatched = "unmatched"
)

// chain wraps next in the middleware of both listeners, outermost first:
// security headers, correlation id, access log, panic recovery. The HTTPS
// listener adds the body limit inside it.
func (s *Server) chain(sendHSTS bool, next http.Handler) http.Handler {
	return securityHeaders(sendHSTS, correlationID(s.accessLog(s.recoverPanic(next))))
}

// securityHeaders sets the headers of SEC-017 (and HSTS, SEC-016) before
// anything else runs, so that every response carries them.
func securityHeaders(sendHSTS bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		if sendHSTS {
			h.Set("Strict-Transport-Security", hsts)
		}
		if isAPI(r) {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// correlationID echoes a valid inbound id or generates one (SPEC-005 D15).
func correlationID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var id string
		if in := r.Header.Values(HeaderCorrelationID); len(in) == 1 && validCorrelationID(in[0]) {
			id = in[0]
		} else {
			id = logging.NewID()
		}
		w.Header().Set(HeaderCorrelationID, id)
		next.ServeHTTP(w, r.WithContext(logging.WithCorrelationID(r.Context(), id)))
	})
}

// validCorrelationID accepts 1 to 64 ASCII letters, digits, ".", "_" and "-":
// enough for UUIDs and trace ids, and harmless in logs and headers.
func validCorrelationID(id string) bool {
	if id == "" || len(id) > maxCorrelationIDLen {
		return false
	}
	return strings.IndexFunc(id, func(c rune) bool {
		return (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') &&
			c != '.' && c != '_' && c != '-'
	}) < 0
}

// accessLog records method, route template, status and duration. It never logs
// the path, the query string, headers or bodies.
func (s *Server) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &recorder{ResponseWriter: w}
		returned := false
		defer func() {
			status := rec.status
			switch {
			case status != 0:
			case returned:
				status = http.StatusOK
			default: // aborted before writing a header
				status = http.StatusInternalServerError
			}
			s.log.InfoContext(r.Context(), "http request",
				"method", method(r.Method),
				"route", s.route(r),
				"status", status,
				"duration_ms", float64(time.Since(start).Microseconds())/1000)
		}()
		next.ServeHTTP(rec, r)
		returned = true
	})
}

func method(m string) string {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return m
	}
	return "other"
}

func (s *Server) route(r *http.Request) string {
	switch {
	case r.Pattern == routeRedirect:
		return routeRedirect
	case !isAPI(r):
		return routeUI
	}
	var route string
	if s.opts.Route != nil {
		route = s.opts.Route(r)
	} else if i := strings.IndexByte(r.Pattern, '/'); i >= 0 {
		route = r.Pattern[i:] // drops the method and host of the pattern
	}
	if route == "" {
		return routeUnmatched
	}
	return route
}

// recoverPanic logs a panic (redacted) and answers 500 without details. If the
// response has already started, the connection is aborted instead.
func (s *Server) recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		before := w.Header().Clone()
		rec := &recorder{ResponseWriter: w}
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if err, ok := v.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				panic(v)
			}
			logging.LogPanic(r.Context(), s.log, v)
			if rec.status != 0 {
				panic(http.ErrAbortHandler)
			}
			// Drop what the handler had prepared, for example cookies.
			restore(w.Header(), before)
			s.opts.Problem.WriteProblem(w, r, http.StatusInternalServerError, CodeInternalError)
		}()
		next.ServeHTTP(rec, r)
	})
}

func restore(h, saved http.Header) {
	clear(h)
	maps.Copy(h, saved)
}

// limitBody enforces the request body limit of SEC-018. A declared length over
// the limit is rejected without reading. Otherwise reading past the limit fails
// with *http.MaxBytesError, which the handler maps to 413; if the handler
// writes no response, this middleware does.
func (s *Server) limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		limit := DefaultBodyLimit
		if s.opts.BodyLimit != nil {
			if n := s.opts.BodyLimit(r); n > 0 {
				limit = n
			}
		}
		if r.ContentLength > limit {
			s.tooLarge(w, r)
			return
		}
		if r.Body == nil || r.Body == http.NoBody {
			next.ServeHTTP(w, r)
			return
		}
		body := &limitedBody{ReadCloser: http.MaxBytesReader(w, r.Body, limit)}
		// Changed in place, so that the access log sees r.Pattern.
		r.Body = body
		before := w.Header().Clone()
		rec := &recorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		if body.exceeded && rec.status == 0 {
			restore(w.Header(), before)
			s.tooLarge(w, r)
		}
	})
}

func (s *Server) tooLarge(w http.ResponseWriter, r *http.Request) {
	if r.ProtoMajor == 1 {
		// Do not drain the rest of the body to reuse the connection.
		w.Header().Set("Connection", "close")
	}
	s.opts.Problem.WriteProblem(w, r, http.StatusRequestEntityTooLarge, CodePayloadTooLarge)
}

type limitedBody struct {
	io.ReadCloser
	exceeded bool
}

func (b *limitedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		b.exceeded = true
	}
	return n, err
}

// recorder remembers the final status; 0 means nothing was written.
type recorder struct {
	http.ResponseWriter
	status int
}

func (w *recorder) WriteHeader(code int) {
	if w.status == 0 && (code >= http.StatusOK || code == http.StatusSwitchingProtocols) {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *recorder) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// Flush supports streaming handlers that assert http.Flusher.
func (w *recorder) Flush() { _ = w.FlushError() }

// FlushError is used by http.ResponseController.
func (w *recorder) FlushError() error {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (w *recorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }
