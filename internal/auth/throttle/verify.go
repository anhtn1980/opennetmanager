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
	slots  chan struct{}
}

func NewVerifier(hasher Hasher) (*Verifier, error) {
	if hasher == nil {
		return nil, errors.New("password hasher is required")
	}
	return &Verifier{hasher: hasher, slots: make(chan struct{}, MaxConcurrentVerifications)}, nil
}

// Verify uses dummy work for users without a local credential. A canceled
// request can leave the queue without starting password verification.
func (v *Verifier) Verify(ctx context.Context, password, encoded string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case v.slots <- struct{}{}:
		defer func() { <-v.slots }()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if encoded == "" {
		return v.hasher.VerifyUnknown(password)
	}
	return v.hasher.Verify(password, encoded)
}
