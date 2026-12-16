//go:build integration

package token

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/anhtn1980/opennetmanager/internal/auth/store"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
)

func TestTokenLifecycle(t *testing.T) {
	ctx := t.Context()
	db := testdb.New(t)
	st := store.New(db.App)
	user, err := st.CreateUser(ctx, store.NewUser{Username: "token-test", DisplayName: "Token test"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	service, err := New(st, func(_ context.Context, id uuid.UUID, scope string) (bool, error) {
		return id == user.ID && scope == "inventory.read", nil
	}, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	if _, raw, err := service.Create(ctx, user.ID, "too broad", []string{"inventory.write"}, now.Add(time.Hour)); raw != "" || !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("scope denial: %v", err)
	}
	if _, raw, err := service.Create(ctx, user.ID, "too long", nil, now.Add(MaxLifetime+time.Second)); raw != "" || !errors.Is(err, ErrInvalidExpiry) {
		t.Fatalf("expiry denial: %v", err)
	}
	row, raw, err := service.Create(ctx, user.ID, "limited", []string{"inventory.read", "inventory.read"}, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if !validFormat(raw) || row.Prefix != raw[:store.PrefixLength] || len(row.Scopes) != 1 {
		t.Fatal("issued token or metadata is malformed")
	}
	var hash []byte
	if err := db.App.QueryRow(ctx, "SELECT token_hash FROM onm.api_token WHERE id=$1", row.ID).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	digest := store.Hash(raw)
	if !bytes.Equal(hash, digest[:]) || bytes.Contains(hash, []byte(raw)) {
		t.Fatal("stored credential is not hash-only")
	}
	ip := netip.MustParseAddr("192.0.2.10")
	principal, err := service.Authenticate(ctx, raw, ip)
	if err != nil || !principal.IsToken || principal.TokenID != row.ID {
		t.Fatalf("authentication: %v", err)
	}
	first := now
	now = now.Add(30 * time.Second)
	if _, err := service.Authenticate(ctx, raw, netip.MustParseAddr("192.0.2.20")); err != nil {
		t.Fatal(err)
	}
	current, err := st.GetToken(ctx, row.ID)
	if err != nil || current.LastUsedAt == nil || !first.Equal(*current.LastUsedAt) || current.LastUsedIP != ip {
		t.Fatalf("usage was not rate limited: %v", err)
	}
	now = now.Add(time.Minute)
	if _, err := service.Authenticate(ctx, raw, ip); err != nil {
		t.Fatal(err)
	}
	current, err = st.GetToken(ctx, row.ID)
	if err != nil || current.LastUsedAt == nil || !now.Equal(*current.LastUsedAt) {
		t.Fatalf("usage was not updated: %v", err)
	}
	if err := service.Revoke(ctx, user.ID, row.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Authenticate(ctx, raw, ip); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("revoked token: %v", err)
	}
	_, expiring, err := service.Create(ctx, user.ID, "expiry", []string{"inventory.read"}, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	if _, err := service.Authenticate(ctx, expiring, ip); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("expired token: %v", err)
	}
}
