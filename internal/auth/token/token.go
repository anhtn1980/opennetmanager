package token

import (
	"context"
	"crypto/rand"

	"encoding/base64"
	"errors"
	"net/netip"
	"slices"

	"time"

	"github.com/google/uuid"

	"github.com/anhtn1980/opennetmanager/internal/auth/store"
)

const (
	prefix      = "onm_"
	secretSize  = 32
	MaxLifetime = 365 * 24 * time.Hour
)

var (
	ErrPermissionDenied = errors.New("token scope permission denied")
	ErrInvalidExpiry    = errors.New("token must expire within 365 days")
	ErrUnauthenticated  = errors.New("invalid API token")
)

type Store interface {
	CreateToken(context.Context, store.NewToken) (store.Token, error)
	LookupToken(context.Context, store.Digest, time.Time) (store.Token, error)
	GetUser(context.Context, uuid.UUID) (store.User, error)
	MarkTokenUsed(context.Context, uuid.UUID, time.Time, netip.Addr) (bool, error)
	RevokeUserToken(context.Context, uuid.UUID, uuid.UUID, time.Time) error
	RevokeTokens(context.Context, uuid.UUID, time.Time) (int64, error)
}

// ScopeAllowed checks both catalogue membership and the user's effective permission.
type ScopeAllowed func(context.Context, uuid.UUID, string) (bool, error)

type Service struct {
	store   Store
	allowed ScopeAllowed
	now     func() time.Time
}

func New(db Store, allowed ScopeAllowed, now func() time.Time) (*Service, error) {
	if db == nil || allowed == nil {
		return nil, errors.New("token store and permission check are required")
	}
	if now == nil {
		now = time.Now
	}
	return &Service{store: db, allowed: allowed, now: now}, nil
}

// Create returns the plaintext once. The persisted and returned metadata
// contain only the public display prefix.
func (s *Service) Create(ctx context.Context, user uuid.UUID, name string, scopes []string, expires time.Time) (store.Token, string, error) {
	now := s.now().UTC()
	if !expires.After(now) || expires.After(now.Add(MaxLifetime)) {
		return store.Token{}, "", ErrInvalidExpiry
	}
	scopes = slices.Clone(scopes)
	slices.Sort(scopes)
	scopes = slices.Compact(scopes)
	for _, scope := range scopes {
		ok, err := s.allowed(ctx, user, scope)
		if err != nil {
			return store.Token{}, "", err
		}
		if !ok {
			return store.Token{}, "", ErrPermissionDenied
		}
	}
	if len(scopes) == 0 {
		return store.Token{}, "", ErrPermissionDenied
	}
	for range 8 {
		var secret [secretSize]byte
		rand.Read(secret[:])
		raw := prefix + base64.RawURLEncoding.EncodeToString(secret[:])
		row, err := s.store.CreateToken(ctx, store.NewToken{
			UserID: user, Name: name, Prefix: raw[:store.PrefixLength], Hash: store.Hash(raw), Scopes: scopes, ExpiresAt: expires.UTC(),
		})
		if errors.Is(err, store.ErrPrefixTaken) {
			continue
		}
		if err != nil {
			return store.Token{}, "", err
		}
		return row, raw, nil
	}
	return store.Token{}, "", store.ErrPrefixTaken
}

// Principal carries the token identity and its scope ceiling. The authorizer
// intersects those scopes with the user's current effective permissions.
type Principal struct {
	User    store.User
	TokenID uuid.UUID
	Scopes  []string
	IsToken bool
}

func (s *Service) Authenticate(ctx context.Context, raw string, ip netip.Addr) (Principal, error) {
	if !validFormat(raw) {
		return Principal{}, ErrUnauthenticated
	}
	now := s.now().UTC()
	row, err := s.store.LookupToken(ctx, store.Hash(raw), now)
	if errors.Is(err, store.ErrNotFound) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, err
	}
	user, err := s.store.GetUser(ctx, row.UserID)
	if errors.Is(err, store.ErrNotFound) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, err
	}
	if user.Status != store.StatusActive {
		return Principal{}, ErrUnauthenticated
	}
	if row.LastUsedAt == nil || !now.Before(row.LastUsedAt.Add(store.TouchInterval)) {
		if _, err := s.store.MarkTokenUsed(ctx, row.ID, now, ip); err != nil {
			return Principal{}, err
		}
	}
	return Principal{User: user, TokenID: row.ID, Scopes: slices.Clone(row.Scopes), IsToken: true}, nil
}

func validFormat(raw string) bool {
	if len(raw) != len(prefix)+base64.RawURLEncoding.EncodedLen(secretSize) {
		return false
	}
	if raw[:len(prefix)] != prefix {
		return false
	}
	var decoded [secretSize]byte
	n, err := base64.RawURLEncoding.Strict().Decode(decoded[:], []byte(raw[len(prefix):]))
	return err == nil && n == secretSize
}

func (s *Service) Revoke(ctx context.Context, user, id uuid.UUID) error {
	return s.store.RevokeUserToken(ctx, user, id, s.now().UTC())
}

func (s *Service) RevokeAll(ctx context.Context, user uuid.UUID) (int64, error) {
	return s.store.RevokeTokens(ctx, user, s.now().UTC())
}
