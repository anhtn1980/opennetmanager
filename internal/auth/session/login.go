package session

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"

	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/auth/store"
	"github.com/anhtn1980/opennetmanager/internal/auth/throttle"
	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
)

// ErrLoginFailed covers rejected credentials and throttling. HTTP callers use
// the same public problem response for both.
var ErrLoginFailed = errors.New("login failed")

var errLoginThrottled = errors.New("login throttled")

type LoginService struct {
	sessions *Service
	db       *store.Store
	verifier *throttle.Verifier
	limiter  throttle.Limiter
	audit    *audit.Writer
	metrics  *metrics.Security
}

func NewLoginService(sessions *Service, db *store.Store, verifier *throttle.Verifier, writer *audit.Writer, meter *metrics.Security) (*LoginService, error) {
	if sessions == nil || db == nil || verifier == nil || writer == nil || meter == nil {
		return nil, errors.New("login dependencies are required")
	}
	return &LoginService{sessions: sessions, db: db, verifier: verifier, audit: writer, metrics: meter}, nil
}

// Login verifies credentials and issues a fresh server-generated session.
// Address must be taken from the trusted transport boundary.
func (l *LoginService) Login(ctx context.Context, username, password string, ip netip.Addr, agent string) (store.Session, *http.Cookie, error) {
	if l.limiter.RetryAfter(username, ip, l.sessions.now()) > 0 {
		l.metrics.AuthThrottled.Inc()
		return store.Session{}, nil, l.reject(ctx, store.User{}, ip, true)
	}
	credentials, err := l.db.CredentialsByUsername(ctx, username)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return store.Session{}, nil, err
	}
	err = l.verifier.Admit(ctx, func(verify func(password, encoded string) error) error {
		if l.limiter.RetryAfter(username, ip, l.sessions.now()) > 0 {
			return errLoginThrottled
		}
		verifyErr := verify(password, string(credentials.PasswordHash))
		if err := ctx.Err(); err != nil {
			return err
		}
		if verifyErr != nil || credentials.PasswordHash == "" || credentials.User.Status != store.StatusActive {
			l.limiter.Failure(username, ip, l.sessions.now())
			return ErrLoginFailed
		}
		return nil
	})
	switch {
	case errors.Is(err, errLoginThrottled):
		l.metrics.AuthThrottled.Inc()
		return store.Session{}, nil, l.reject(ctx, store.User{}, ip, true)
	case errors.Is(err, ErrLoginFailed):
		return store.Session{}, nil, l.failed(ctx, credentials.User, ip)
	case err != nil:
		return store.Session{}, nil, err
	}

	_, absolute, err := l.sessions.limits(ctx)
	if err != nil {
		return store.Session{}, nil, err
	}
	now := l.sessions.now().UTC()

	var row store.Session
	var cookie *http.Cookie
	err = l.db.CompleteLogin(ctx, credentials.User.ID, credentials.PasswordHash, now, func(q *store.Queries) error {
		sessions := *l.sessions
		sessions.store = q
		var issueErr error
		row, cookie, issueErr = sessions.issue(ctx, credentials.User.ID, ip, agent, now, absolute)
		return issueErr
	})
	if errors.Is(err, store.ErrNotFound) {
		l.limiter.Failure(username, ip, l.sessions.now())
		return store.Session{}, nil, l.failed(ctx, credentials.User, ip)
	}
	if err != nil {
		return store.Session{}, nil, err
	}
	l.limiter.Success(username)
	return row, cookie, nil
}

func (l *LoginService) failed(ctx context.Context, user store.User, ip netip.Addr) error {
	l.metrics.AuthLoginFailures.Inc()
	var bookkeeping error
	if user.Username != "" {
		_, bookkeeping = l.db.RecordLoginFailure(ctx, user.ID)
		if errors.Is(bookkeeping, store.ErrNotFound) {
			bookkeeping = nil
		}
	}
	rejection := l.reject(ctx, user, ip, false)
	if bookkeeping != nil {
		return errors.Join(bookkeeping, rejection)
	}
	return rejection
}

func (l *LoginService) reject(ctx context.Context, user store.User, ip netip.Addr, throttled bool) error {
	record := audit.Record{ActorType: "system", Action: "auth.login_failed", Outcome: "denied"}
	if user.Username != "" {
		record.ActorType, record.ActorID = "user", &user.ID
	}
	if ip.IsValid() {
		ip = ip.Unmap().WithZone("")
		record.ClientIP = &ip
	}
	if throttled {
		record.Details = json.RawMessage(`{"throttled":true}`)
	}
	if err := l.audit.Write(ctx, record); err != nil {
		return err
	}
	return ErrLoginFailed
}
