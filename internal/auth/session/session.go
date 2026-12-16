package session

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"net/netip"
	"time"

	"github.com/google/uuid"

	"github.com/anhtn1980/opennetmanager/internal/auth/store"
	"github.com/anhtn1980/opennetmanager/internal/platform/config"
)

const CookieName = "__Host-onm_session"

var ErrInactive = errors.New("session is inactive")

type Store interface {
	CreateSession(context.Context, store.NewSession) (store.Session, error)
	GetSession(context.Context, store.Digest, time.Time) (store.Session, error)
	TouchSession(context.Context, store.Digest, time.Time) (bool, error)
	RotateSession(context.Context, store.Digest, store.Digest, time.Time) error
	MarkStepUp(context.Context, store.Digest, time.Time) error
	ListSessions(context.Context, uuid.UUID, time.Time, *store.SessionPosition, int) ([]store.Session, error)
	RevokeSession(context.Context, uuid.UUID, store.Digest) error
	RevokeSessions(context.Context, uuid.UUID, ...store.Digest) (int64, error)
}

type Timeouts func(context.Context) (idle, absolute time.Duration, err error)

type Service struct {
	store    Store
	timeouts Timeouts
	now      func() time.Time
}

func New(db Store, timeouts Timeouts, now func() time.Time) (*Service, error) {
	if db == nil || timeouts == nil {
		return nil, errors.New("session store and timeout source are required")
	}
	if now == nil {
		now = time.Now
	}
	return &Service{db, timeouts, now}, nil
}

func (s *Service) limits(ctx context.Context) (time.Duration, time.Duration, error) {
	idle, absolute, err := s.timeouts(ctx)
	if err != nil {
		return 0, 0, err
	}
	if idle < config.MinIdleTimeout || idle > config.MaxIdleTimeout ||
		absolute < config.MinAbsoluteTimeout || absolute > config.MaxAbsoluteTimeout {
		return 0, 0, errors.New("session timeout outside configured bounds")
	}
	return idle, absolute, nil
}

func (s *Service) Issue(ctx context.Context, user uuid.UUID, ip netip.Addr, agent string) (store.Session, *http.Cookie, error) {
	_, absolute, err := s.limits(ctx)
	if err != nil {
		return store.Session{}, nil, err
	}
	return s.issue(ctx, user, ip, agent, s.now().UTC(), absolute)
}

func (s *Service) issue(ctx context.Context, user uuid.UUID, ip netip.Addr, agent string, now time.Time, absolute time.Duration) (store.Session, *http.Cookie, error) {
	secret := rand.Text()
	out, err := s.store.CreateSession(ctx, store.NewSession{
		IDHash: store.Hash(secret), UserID: user, CreatedAt: now, ExpiresAt: now.Add(absolute),
		ClientIP: ip, UserAgent: agent,
	})
	if err != nil {
		return store.Session{}, nil, err
	}
	return out, cookie(secret), nil
}

func (s *Service) lookup(ctx context.Context, secret string, now time.Time) (store.Session, error) {
	if secret == "" {
		return store.Session{}, ErrInactive
	}
	idle, absolute, err := s.limits(ctx)
	if err != nil {
		return store.Session{}, err
	}
	row, err := s.store.GetSession(ctx, store.Hash(secret), now)
	if errors.Is(err, store.ErrNotFound) {
		return store.Session{}, ErrInactive
	}
	if err != nil {
		return store.Session{}, err
	}
	if !active(row, now, idle, absolute) {
		return store.Session{}, ErrInactive
	}
	return row, nil
}

func active(row store.Session, now time.Time, idle, absolute time.Duration) bool {
	return now.Before(row.ExpiresAt) && now.Before(row.CreatedAt.Add(absolute)) && now.Before(row.LastSeenAt.Add(idle))
}

func (s *Service) Authenticate(ctx context.Context, secret string) (store.Session, error) {
	now := s.now().UTC()
	row, err := s.lookup(ctx, secret, now)
	if err != nil {
		return store.Session{}, err
	}
	touched, err := s.store.TouchSession(ctx, row.IDHash, now)
	if err != nil {
		return store.Session{}, err
	}
	if touched {
		row.LastSeenAt = now
	}
	return row, nil
}

func (s *Service) Rotate(ctx context.Context, secret string) (*http.Cookie, error) {
	now := s.now().UTC()
	row, err := s.lookup(ctx, secret, now)
	if err != nil {
		return nil, err
	}
	replacement := rand.Text()
	if err := s.store.RotateSession(ctx, row.IDHash, store.Hash(replacement), now); err != nil {
		return nil, err
	}
	return cookie(replacement), nil
}

func (s *Service) MarkStepUp(ctx context.Context, secret string) error {
	now := s.now().UTC()
	row, err := s.lookup(ctx, secret, now)
	if err != nil {
		return err
	}
	return s.store.MarkStepUp(ctx, row.IDHash, now)
}

func StepUpValid(row store.Session, now time.Time) bool {
	return row.StepUpAt != nil && !now.Before(*row.StepUpAt) && now.Before(row.StepUpAt.Add(5*time.Minute))
}

func PublicID(hash store.Digest) string { return base64.RawURLEncoding.EncodeToString(hash[:]) }

func cookie(value string) *http.Cookie {
	return &http.Cookie{Name: CookieName, Value: value, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode}
}

func ClearCookie() *http.Cookie {
	out := cookie("")
	out.MaxAge = -1
	return out
}

func (s *Service) Logout(ctx context.Context, user uuid.UUID, secret string) error {
	err := s.store.RevokeSession(ctx, user, store.Hash(secret))
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	return err
}

func (s *Service) Revoke(ctx context.Context, user uuid.UUID, publicID string) error {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(publicID)
	if err != nil {
		return store.ErrNotFound
	}
	digest, err := store.DigestFromBytes(raw)
	if err != nil {
		return store.ErrNotFound
	}
	return s.store.RevokeSession(ctx, user, digest)
}

func (s *Service) RevokeAll(ctx context.Context, user uuid.UUID) (int64, error) {
	return s.store.RevokeSessions(ctx, user)
}

// List returns a page of active sessions in store order, using the last
// returned session as the cursor. Expired rows do not consume page capacity.
func (s *Service) List(ctx context.Context, user uuid.UUID, after *store.SessionPosition, limit int) ([]store.Session, error) {
	idle, absolute, err := s.limits(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()
	if limit <= 0 {
		limit = store.DefaultLimit
	}
	limit = min(limit, store.MaxLimit+1)
	out := make([]store.Session, 0, limit)
	for len(out) < limit {
		page, err := s.store.ListSessions(ctx, user, now, after, limit)
		if err != nil {
			return nil, err
		}
		for _, row := range page {
			if active(row, now, idle, absolute) {
				out = append(out, row)
				if len(out) == limit {
					return out, nil
				}
			}
		}
		if len(page) < limit {
			break
		}
		last := page[len(page)-1]
		after = &store.SessionPosition{CreatedAt: last.CreatedAt, IDHash: last.IDHash}
	}
	return out, nil
}
