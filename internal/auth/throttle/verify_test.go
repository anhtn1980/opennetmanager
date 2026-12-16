package throttle

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/auth/password"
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
	var workers sync.WaitGroup
	defer func() { close(h.release); workers.Wait() }()
	v, err := NewVerifier(h)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < MaxConcurrentVerifications; i++ {
		encoded := ""
		if i%2 == 0 {
			encoded = "known"
		}
		workers.Add(1)
		go func() { defer workers.Done(); _ = v.Verify(t.Context(), "password", encoded) }()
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
	second, err := NewVerifier(h)
	if err != nil {
		t.Fatal(err)
	}
	go func() { done <- second.Verify(ctx, "password", "") }()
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

func TestKnownAndUnknownVerificationTiming(t *testing.T) {
	if testing.Short() {
		t.Skip("runs real Argon2id derivations")
	}
	hasher, err := password.NewHasher(password.Params{MemoryKiB: password.MinMemoryKiB, Iterations: password.MinIterations, Parallelism: 1})
	if err != nil {
		t.Fatal(err)
	}
	v, err := NewVerifier(hasher)
	if err != nil {
		t.Fatal(err)
	}
	encoded := hasher.Hash("correct-password")
	known, unknown := make([]time.Duration, 0, 9), make([]time.Duration, 0, 9)
	measure := func(hash string) time.Duration {
		start := time.Now()
		if err := v.Verify(t.Context(), "incorrect-password", hash); !errors.Is(err, password.ErrMismatch) {
			t.Fatal(err)
		}
		return time.Since(start)
	}
	for i := range 9 {
		if i%2 == 0 {
			known = append(known, measure(encoded))
			unknown = append(unknown, measure(""))
		} else {
			unknown = append(unknown, measure(""))
			known = append(known, measure(encoded))
		}
	}
	slices.Sort(known)
	slices.Sort(unknown)
	fast, slow := min(known[4], unknown[4]), max(known[4], unknown[4])
	if slow*2 > fast*5 {
		t.Fatalf("median known %s, unknown %s", known[4], unknown[4])
	}
}

func TestQueuedAttemptRechecksBackoff(t *testing.T) {
	h := blockedHasher{make(chan bool, MaxConcurrentVerifications+1), make(chan struct{})}
	var workers sync.WaitGroup
	defer func() { close(h.release); workers.Wait() }()
	v, err := NewVerifier(h)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	ip := netip.MustParseAddr("192.0.2.10")
	now := time.Now()
	var limiter Limiter
	fillerRelease := make(chan struct{})
	defer close(fillerRelease)
	ready := make(chan struct{}, MaxConcurrentVerifications)
	for range MaxConcurrentVerifications - 1 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			_ = v.Admit(ctx, func(func(string, string) error) error {
				ready <- struct{}{}
				<-fillerRelease
				return nil
			})
		}()
	}
	installBackoff := make(chan struct{})
	defer func() {
		select {
		case <-installBackoff:
		default:
			close(installBackoff)
		}
	}()
	workers.Add(1)
	go func() {
		defer workers.Done()
		_ = v.Admit(ctx, func(func(string, string) error) error {
			ready <- struct{}{}
			<-installBackoff
			limiter.Failure("account", ip, now)
			return nil
		})
	}()
	for range MaxConcurrentVerifications {
		select {
		case <-ready:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if delay := limiter.RetryAfter("account", ip, now); delay != 0 {
		t.Fatalf("unexpected initial delay %v", delay)
	}
	done := make(chan bool, 1)
	go func() {
		_ = v.Admit(ctx, func(verify func(string, string) error) error {
			blocked := limiter.RetryAfter("account", ip, now) > 0
			done <- blocked
			if blocked {
				return nil
			}
			return verify("password", "")
		})
	}()
	close(installBackoff)
	select {
	case blocked := <-done:
		if !blocked {
			t.Fatal("admitted request ignored new backoff")
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
