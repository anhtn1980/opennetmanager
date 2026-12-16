package throttle

import (
	"context"
	"errors"
)

const MaxConcurrentVerifications = 4

type Hasher interface {
	Verify(password, encoded string) error
	VerifyUnknown(password string) error
}

// Verifier limits concurrent Argon2id work across known and unknown accounts.
// Create one per application and share it across login and step-up.
type Verifier struct {
	hasher Hasher
}

func NewVerifier(hasher Hasher) (*Verifier, error) {
	if hasher == nil {
		return nil, errors.New("password hasher is required")
	}
	return &Verifier{hasher: hasher}, nil
}

// Verify uses dummy work for users without a local credential. A canceled
// request can leave the queue without starting password verification.
func (v *Verifier) Verify(ctx context.Context, password, encoded string) error {
	return v.Admit(ctx, func(verify func(password, encoded string) error) error {
		return verify(password, encoded)
	})
}

var slots = make(chan struct{}, MaxConcurrentVerifications)

// Admit holds a process-wide slot through verification and failure bookkeeping.
// A caller can recheck throttling after admission and before deriving a key.
func (v *Verifier) Admit(ctx context.Context, attempt func(verify func(password, encoded string) error) error) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case slots <- struct{}{}:
		defer func() { <-slots }()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return attempt(v.verify)
}

func (v *Verifier) verify(password, encoded string) error {
	if encoded == "" {
		return v.hasher.VerifyUnknown(password)
	}
	return v.hasher.Verify(password, encoded)
}
