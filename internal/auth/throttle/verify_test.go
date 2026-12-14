package throttle

import (
	"context"
	"errors"
	"testing"
	"time"
)

type blockedHasher struct {
	entered chan bool
	release chan struct{}
}

func (h blockedHasher) Verify(_, _ string) error     { return h.run(true) }
func (h blockedHasher) VerifyUnknown(_ string) error { return h.run(false) }
func (h blockedHasher) run(known bool) error {
	h.entered <- known
	<-h.release
	return nil
}

func TestVerifierSharesCap(t *testing.T) {
	h := blockedHasher{make(chan bool, MaxConcurrentVerifications+1), make(chan struct{})}
	defer close(h.release)
	v, err := NewVerifier(h)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < MaxConcurrentVerifications; i++ {
		encoded := ""
		if i%2 == 0 {
			encoded = "known"
		}
		go func() { _ = v.Verify(t.Context(), "password", encoded) }()
	}
	for range MaxConcurrentVerifications {
		select {
		case <-h.entered:
		case <-time.After(3 * time.Second):
			t.Fatal("workers did not fill the verification cap")
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- v.Verify(ctx, "password", "") }()
	select {
	case <-h.entered:
		t.Fatal("dummy verification exceeded the shared cap")
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("queued call: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("queued verification did not observe cancellation")
	}
}
