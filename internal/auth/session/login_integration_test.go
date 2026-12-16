//go:build integration

package session

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/auth/store"
	"github.com/anhtn1980/opennetmanager/internal/auth/throttle"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
	"github.com/anhtn1980/opennetmanager/internal/platform/partman"
)

type testHasher struct {
	unknown int
}

func (h *testHasher) Verify(password, _ string) error {
	if password != "expected" {
		return ErrLoginFailed
	}
	return nil
}

func (h *testHasher) VerifyUnknown(string) error {
	h.unknown++
	return ErrLoginFailed
}

func TestLoginAndRotation(t *testing.T) {
	ctx := t.Context()
	db := testdb.New(t)
	st := store.New(db.App)
	user, err := st.CreateUser(ctx, store.NewUser{
		Username: "accounts", DisplayName: "Account",
		PasswordHash: "$argon2id$v=19$m=65536,t=3,p=1$c2FsdHNhbHQ$aGFzaGhhc2g",
	})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	registry, err := metrics.New()
	if err != nil {
		t.Fatal(err)
	}
	meter, err := registry.Security()
	if err != nil {
		t.Fatal(err)
	}
	partitions, err := partman.New(db.Maint, registry)
	if err != nil {
		t.Fatal(err)
	}
	if err := audit.RegisterPartitions(partitions); err != nil {
		t.Fatal(err)
	}
	if _, err := partitions.EnsurePartitions(ctx, now); err != nil {
		t.Fatal(err)
	}
	sessions, err := New(st, func(_ context.Context) (time.Duration, time.Duration, error) {
		return 30 * time.Minute, 12 * time.Hour, nil
	}, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	hasher := new(testHasher)
	verifier, err := throttle.NewVerifier(hasher)
	if err != nil {
		t.Fatal(err)
	}
	login, err := NewLoginService(sessions, st, verifier, audit.NewWriter(db.App), meter)
	if err != nil {
		t.Fatal(err)
	}

	ip := netip.MustParseAddr("192.0.2.10")
	for _, name := range []string{"unknown", "unknown", "accounts"} {
		if name == "accounts" {
			now = now.Add(time.Second)
		}
		_, cookie, err := login.Login(ctx, name, "wrong", ip, "test")
		if !errors.Is(err, ErrLoginFailed) || cookie != nil {
			t.Fatalf("failed login returned a session or wrong error: %v", err)
		}
	}
	if hasher.unknown != 1 {
		t.Fatalf("dummy verification count: %d", hasher.unknown)
	}
	var auditCount int
	err = db.App.QueryRow(ctx, "SELECT count(*) FROM onm.audit_record WHERE action = 'auth.login_failed'").Scan(&auditCount)
	if err != nil || auditCount != 3 {
		t.Fatalf("login failure audits: %d, %v", auditCount, err)
	}

	now = now.Add(time.Minute)
	row, cookie, err := login.Login(ctx, "accounts", "expected", ip, "test")
	if err != nil || cookie == nil || row.UserID != user.ID {
		t.Fatalf("login failed: %v", err)
	}
	replacement, err := sessions.Rotate(ctx, cookie.Value)
	if err != nil || replacement.Value == cookie.Value {
		t.Fatalf("rotation failed: %v", err)
	}
	if _, err := sessions.Authenticate(ctx, cookie.Value); !errors.Is(err, ErrInactive) {
		t.Fatalf("old token remained valid: %v", err)
	}
	if err := sessions.MarkStepUp(ctx, replacement.Value); err != nil {
		t.Fatal(err)
	}
	active, err := sessions.Authenticate(ctx, replacement.Value)
	if err != nil || !StepUpValid(active, now) {
		t.Fatalf("step-up state: %v", err)
	}
	if err := sessions.Revoke(ctx, user.ID, PublicID(active.IDHash)); err != nil {
		t.Fatal(err)
	}
	if _, err := sessions.Authenticate(ctx, replacement.Value); !errors.Is(err, ErrInactive) {
		t.Fatalf("revoked token remained valid: %v", err)
	}
}
