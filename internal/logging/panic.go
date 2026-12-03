package logging

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"runtime/debug"

	"github.com/anhtn1980/opennetmanager/internal/redact"
)

// NewID returns a random 128-bit identifier in hex, for correlation ids.
func NewID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails since Go 1.24
	return hex.EncodeToString(b[:])
}

// LogPanic records a recovered panic with a redacted value and stack, and
// returns the correlation id under which it was logged (the one in ctx, or a
// new one). Only that id may be shown to clients. Call it from the deferred
// function that called recover, so the stack is that of the panic:
//
//	defer func() {
//		if v := recover(); v != nil {
//			id := logging.LogPanic(ctx, log, v)
//			writeInternalError(w, id)
//		}
//	}()
func LogPanic(ctx context.Context, log *slog.Logger, recovered any) string {
	if ctx == nil {
		ctx = context.Background()
	}
	id := CorrelationID(ctx)
	if id == "" {
		id = NewID()
		ctx = WithCorrelationID(ctx, id)
	}
	var attrs []any
	if _, ours := log.Handler().(*handler); !ours {
		attrs = []any{KeyCorrelationID, id}
	}
	// Redact here as well, in case log is not a logger from New.
	log.ErrorContext(ctx, "panic recovered", append(attrs,
		"panic", redact.Redact(recovered),
		"stack", redact.String(string(debug.Stack())),
	)...)
	return id
}
