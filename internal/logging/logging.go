// Package logging is the only way OpenNetManager writes logs: log/slog with
// JSON output, context correlation fields and the redaction layer of
// internal/redact (SPEC-004 SEC-044).
//
// Log messages must be constant strings. Untrusted data goes into attributes,
// where it is encoded as a JSON value; never concatenate it into the message:
//
//	log.InfoContext(ctx, "device rejected login", "username", name)
//
// Attribute keys must be constants too. Keys are not de-duplicated: an
// attribute named time, level, msg, correlation_id, request_id or component
// yields a second JSON member of that name, which many parsers prefer over the
// first. Never use those names, or untrusted data, as keys.
package logging

import (
	"context"
	"io"
	"log/slog"
	"slices"

	"github.com/anhtn1980/opennetmanager/internal/redact"
)

// Attribute keys added from the context.
const (
	KeyCorrelationID = "correlation_id"
	KeyRequestID     = "request_id"
	KeyComponent     = "component"
)

type ctxKey string

// WithCorrelationID returns a context whose log records carry the id.
func WithCorrelationID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKey(KeyCorrelationID), id)
}

// WithRequestID returns a context whose log records carry the request id.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, ctxKey(KeyRequestID), id)
}

// WithComponent returns a context whose log records carry the component name.
func WithComponent(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, ctxKey(KeyComponent), name)
}

// CorrelationID returns the correlation id stored in ctx, or "".
func CorrelationID(ctx context.Context) string { return value(ctx, KeyCorrelationID) }

// RequestID returns the request id stored in ctx, or "".
func RequestID(ctx context.Context) string { return value(ctx, KeyRequestID) }

// Component returns the component name stored in ctx, or "".
func Component(ctx context.Context) string { return value(ctx, KeyComponent) }

func value(ctx context.Context, key string) string {
	if ctx == nil {
		return ""
	}
	s, _ := ctx.Value(ctxKey(key)).(string)
	return s
}

// Options configures New. The zero value logs at Info.
type Options struct {
	Level slog.Leveler
	// Component is used when the context carries none.
	Component string
}

// New returns a redacting JSON logger writing to w.
func New(w io.Writer, o Options) *slog.Logger {
	base := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: o.Level, ReplaceAttr: replace})
	return slog.New(&handler{base: base, built: base, component: o.Component})
}

// handler keeps the context attributes at the top level even after WithGroup,
// by re-applying the With* calls on top of them.
type handler struct {
	base      slog.Handler // without any With* applied
	built     slog.Handler // base with ops applied
	ops       []func(slog.Handler) slog.Handler
	component string
}

func (h *handler) Enabled(ctx context.Context, l slog.Level) bool { return h.base.Enabled(ctx, l) }

func (h *handler) Handle(ctx context.Context, r slog.Record) error {
	var attrs []slog.Attr
	component := Component(ctx)
	if component == "" {
		component = h.component
	}
	for _, a := range [][2]string{
		{KeyCorrelationID, CorrelationID(ctx)},
		{KeyRequestID, RequestID(ctx)},
		{KeyComponent, component},
	} {
		if a[1] != "" {
			attrs = append(attrs, slog.String(a[0], a[1]))
		}
	}
	if len(attrs) == 0 {
		return h.built.Handle(ctx, r)
	}
	next := h.base.WithAttrs(attrs)
	for _, op := range h.ops {
		next = op(next)
	}
	return next.Handle(ctx, r)
}

func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	attrs = slices.Clone(attrs)
	return h.with(func(n slog.Handler) slog.Handler { return n.WithAttrs(attrs) })
}

func (h *handler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	return h.with(func(n slog.Handler) slog.Handler { return n.WithGroup(name) })
}

func (h *handler) with(op func(slog.Handler) slog.Handler) slog.Handler {
	c := *h
	c.built = op(h.built)
	c.ops = append(slices.Clip(h.ops), op)
	return &c
}

// replace redacts every non-group attribute, including the message. slog has
// already resolved LogValuers when it is called.
func replace(groups []string, a slog.Attr) slog.Attr {
	sensitive := redact.IsSensitiveKey(a.Key) || slices.ContainsFunc(groups, redact.IsSensitiveKey)
	a.Key = redact.String(a.Key)
	switch kind := a.Value.Kind(); {
	case sensitive:
		isNil := kind == slog.KindAny && a.Value.Any() == nil
		if kind != slog.KindBool && !isNil {
			a.Value = slog.StringValue(redact.Placeholder)
		}
	case kind == slog.KindString:
		a.Value = slog.StringValue(redact.String(a.Value.String()))
	case kind == slog.KindAny:
		// The built-in level attribute is a slog.Level and must stay one.
		if _, ok := a.Value.Any().(slog.Level); !ok {
			a.Value = slog.AnyValue(redact.Redact(a.Value.Any()))
		}
	}
	return a
}
