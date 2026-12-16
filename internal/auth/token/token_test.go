package token

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/anhtn1980/opennetmanager/internal/auth/store"
)

type collisionStore struct {
	Store
	attempts []store.NewToken
}

func (s *collisionStore) CreateToken(_ context.Context, in store.NewToken) (store.Token, error) {
	s.attempts = append(s.attempts, in)
	if len(s.attempts) < 3 {
		return store.Token{}, store.ErrPrefixTaken
	}
	return store.Token{Prefix: in.Prefix}, nil
}

func TestCreateRetriesPrefixCollision(t *testing.T) {
	db := new(collisionStore)
	now := time.Now()
	service, err := New(db, func(context.Context, uuid.UUID, string) (bool, error) { return true, nil }, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.Create(t.Context(), uuid.Nil, "empty", nil, now.Add(time.Hour)); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("empty scope: %v", err)
	}
	row, raw, err := service.Create(t.Context(), uuid.Nil, "token", []string{"inventory.read"}, now.Add(time.Hour))
	if err != nil || !validFormat(raw) || len(db.attempts) != 3 || row.Prefix != db.attempts[2].Prefix {
		t.Fatalf("issuance failed: %v", err)
	}
	if db.attempts[0].Hash == db.attempts[1].Hash || db.attempts[1].Hash == db.attempts[2].Hash || store.Hash(raw) != db.attempts[2].Hash {
		t.Fatal("issuance reused a secret or returned an unpersisted secret")
	}
}
