package store

import (
	"crypto/sha256"
	"fmt"
	"io"
	"log/slog"
	"strings"
)

const redacted = "[redacted]"

// Digest is the SHA-256 of a session cookie value or of an API token, the only
// form in which the store knows either (SEC-004, SEC-006). Formatting, logging
// and marshalling it prints a placeholder; use d[:] where the bytes are meant,
// such as the public session id of SPEC-005.
type Digest [sha256.Size]byte

// Hash returns the digest of a secret. The secret must be random with at least
// 128 bits of entropy: a fast hash does not protect a guessable one.
func Hash(secret string) Digest { return sha256.Sum256([]byte(secret)) }

// DigestFromBytes returns the digest held in b.
func DigestFromBytes(b []byte) (Digest, error) {
	var d Digest
	if len(b) != len(d) {
		return d, &ValidationError{"digest", "is not a SHA-256 digest"}
	}
	copy(d[:], b)
	return d, nil
}

// check refuses a digest that was never set.
func (d Digest) check(field string) error {
	if d == (Digest{}) {
		return &ValidationError{field, "is missing"}
	}
	return nil
}

// Format implements fmt.Formatter.
func (Digest) Format(s fmt.State, _ rune) { _, _ = io.WriteString(s, redacted) }

// LogValue implements slog.LogValuer.
func (Digest) LogValue() slog.Value { return slog.StringValue(redacted) }

// MarshalText implements encoding.TextMarshaler.
func (Digest) MarshalText() ([]byte, error) { return []byte(redacted), nil }

// PasswordHash is an Argon2id hash in the PHC string format (SEC-002), as made
// by internal/auth/password. Formatting, logging and marshalling it prints a
// placeholder; convert it with string(h) to verify a password. The empty value
// means that the user has no local password.
type PasswordHash string

// check refuses anything but an Argon2id PHC string, so that a password cannot
// be stored by mistake.
func (h PasswordHash) check() error {
	if !strings.HasPrefix(string(h), "$argon2id$") {
		return &ValidationError{"password_hash", "is not an Argon2id hash"}
	}
	return nil
}

// Format implements fmt.Formatter.
func (PasswordHash) Format(s fmt.State, _ rune) { _, _ = io.WriteString(s, redacted) }

// LogValue implements slog.LogValuer.
func (PasswordHash) LogValue() slog.Value { return slog.StringValue(redacted) }

// MarshalText implements encoding.TextMarshaler.
func (PasswordHash) MarshalText() ([]byte, error) { return []byte(redacted), nil }
