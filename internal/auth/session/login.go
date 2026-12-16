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
	verify := l.verifier.Verify(ctx, password, string(credentials.PasswordHash))
	if err := ctx.Err(); err != nil {
		return store.Session{}, nil, err
	}
	if verify != nil || credentials.PasswordHash == "" || credentials.User.Status != store.StatusActive {
		return store.Session{}, nil, l.failed(ctx, credentials.User, username, ip)
	}

	var row store.Session
	var cookie *http.Cookie
	err = l.db.CompleteLogin(ctx, credentials.User.ID, credentials.PasswordHash, l.sessions.now().UTC(), func(q *store.Queries) error {
		sessions := *l.sessions
		sessions.store = q
		var issueErr error
		row, cookie, issueErr = sessions.Issue(ctx, credentials.User.ID, ip, agent)
		return issueErr
	})
	if errors.Is(err, store.ErrNotFound) {
		return store.Session{}, nil, l.failed(ctx, credentials.User, username, ip)
	}
	if err != nil {
		return store.Session{}, nil, err
	}
	l.limiter.Success(username)
	return row, cookie, nil
}

func (l *LoginService) failed(ctx context.Context, user store.User, username string, ip netip.Addr) error {
	l.limiter.Failure(username, ip, l.sessions.now())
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
