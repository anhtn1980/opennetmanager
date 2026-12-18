// Package setup creates the first administrator with a one-time setup token
// (CARD-M1-27, SEC-007). There are no default credentials: on a start with no
// users and setup not completed, the server prints a random token to its
// console and keeps only its hash. Completing setup with the token creates the
// admin and disables setup permanently. A token expires TokenLifetime after it
// was issued (Q-M1-SEC-1); restarting the server issues a new one.
package setup

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"strings"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/auth/password"
	"github.com/anhtn1980/opennetmanager/internal/auth/store"
	"github.com/anhtn1980/opennetmanager/internal/auth/throttle"
	"github.com/anhtn1980/opennetmanager/internal/platform/settings"
)

var (
	// ErrCompleted means setup has already been completed (setup-completed, 410).
	ErrCompleted = errors.New("setup: already completed")
	// ErrTokenInvalid means the setup token is wrong or no longer valid
	// (setup-token-invalid, 403).
	ErrTokenInvalid = errors.New("setup: token is invalid")
)

// ThrottledError is returned while refused attempts from the address, or
// refused attempts overall, are being slowed down.
type ThrottledError struct{ RetryAfter time.Duration }

func (e *ThrottledError) Error() string {
	return fmt.Sprintf("setup: too many refused attempts; retry after %s", e.RetryAfter)
}

// Audit actions (SEC-040).
const (
	ActionCompleted = "setup.completed"
	ActionFailed    = "setup.failed"
)

// tokenBytes is the entropy of a setup token: 256 bits.
const tokenBytes = 32

// TokenLifetime is how long a setup token is accepted after it was issued
// (Q-M1-SEC-1).
const TokenLifetime = 24 * time.Hour

// hashPrefix marks the stored digest format.
const hashPrefix = "sha256:"

// throttleKey is the account key of the limiter: refused attempts are slowed
// down per address and, through this shared key, overall.
const throttleKey = "\x00first-run-setup"

// Admin is the first administrator to create.
type Admin struct {
	Username    string
	DisplayName string
	Email       *string
	Password    string
	// Locale defaults to en.
	Locale string
}

// Auditor writes audit records through the pool or a caller's transaction;
// *audit.Writer implements it.
type Auditor interface {
	audit.Sink
	Write(context.Context, ...audit.Record) error
}

// Options are the dependencies of the service.
type Options struct {
	Settings *settings.Service
	Store    *store.Store
	Hasher   *password.Hasher
	Audit    Auditor
	// Console receives the setup notice. It is the server console, not the
	// structured log, so the token never becomes a log field. Defaults to
	// standard error.
	Console io.Writer
	// Now defaults to time.Now.
	Now func() time.Time
	// Random defaults to crypto/rand.
	Random io.Reader
}

// Service runs first-run setup.
type Service struct {
	opts    Options
	limiter throttle.Limiter
}

// New returns the setup service.
func New(o Options) (*Service, error) {
	if o.Settings == nil || o.Store == nil || o.Hasher == nil || o.Audit == nil {
		return nil, errors.New("setup: settings, store, hasher and audit are required")
	}
	if o.Console == nil {
		o.Console = os.Stderr
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Random == nil {
		o.Random = rand.Reader
	}
	return &Service{opts: o}, nil
}

// Required reports whether setup is still needed: no user exists and setup
// has not been completed (SetupStatus.setup_required).
func (s *Service) Required(ctx context.Context) (bool, error) {
	completed, err := settings.Value[bool](ctx, s.opts.Settings, settings.SetupCompleted)
	if err != nil || completed {
		return false, err
	}
	users, err := s.opts.Store.HasUsers(ctx)
	if err != nil {
		return false, err
	}
	return !users, nil
}

// Start runs on every server start. While setup is required it issues a new
// token, which replaces any earlier one, stores only its hash and its expiry
// time and prints it once to the console. Once a user exists it marks setup completed, clears any
// stored token and prints nothing.
func (s *Service) Start(ctx context.Context) error {
	required, err := s.Required(ctx)
	if err != nil {
		return err
	}
	if !required {
		return s.close(ctx)
	}
	raw := make([]byte, tokenBytes)
	if _, err := io.ReadFull(s.opts.Random, raw); err != nil {
		return fmt.Errorf("setup: generate token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	expires := s.opts.Now().UTC().Add(TokenLifetime).Truncate(time.Second)
	err = s.opts.Settings.Update(ctx, nil, func(tx *settings.Tx) error {
		if err := tx.Set(ctx, settings.SetupTokenHash, digest(token)); err != nil {
			return err
		}
		return tx.Set(ctx, settings.SetupTokenExpiresAt, expires.Format(time.RFC3339))
	})
	if err != nil {
		return err
	}
	return s.notice(token, expires)
}

// close makes setup permanently unavailable once a user exists.
func (s *Service) close(ctx context.Context) error {
	completed, err := settings.Value[bool](ctx, s.opts.Settings, settings.SetupCompleted)
	if err != nil {
		return err
	}
	hash, err := settings.Value[string](ctx, s.opts.Settings, settings.SetupTokenHash)
	if err != nil {
		return err
	}
	expires, err := settings.Value[string](ctx, s.opts.Settings, settings.SetupTokenExpiresAt)
	if err != nil {
		return err
	}
	if completed && hash == "" && expires == "" {
		return nil
	}
	return s.opts.Settings.Update(ctx, nil, func(tx *settings.Tx) error {
		if err := tx.Set(ctx, settings.SetupCompleted, true); err != nil {
			return err
		}
		return clearToken(ctx, tx)
	})
}

// clearToken removes the stored token and its expiry.
func clearToken(ctx context.Context, tx *settings.Tx) error {
	if err := tx.Set(ctx, settings.SetupTokenHash, ""); err != nil {
		return err
	}
	return tx.Set(ctx, settings.SetupTokenExpiresAt, "")
}

func (s *Service) notice(token string, expires time.Time) error {
	line := strings.Repeat("=", 72)
	_, err := fmt.Fprintf(s.opts.Console, "\n%s\nOpenNetManager first-run setup\n\n  Setup token: %s\n  Expires:     %s\n\n"+
		"Open the web interface and enter this token to create the first administrator.\n"+
		"It works once, until it expires. Restart the server to get a new token;\n"+
		"a restart before setup is completed always replaces the old one.\n%s\n\n",
		line, token, expires.Format(time.RFC3339), line)
	if err != nil {
		return fmt.Errorf("setup: print the setup notice: %w", err)
	}
	return nil
}

// digest is the stored form of a token.
func digest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hashPrefix + hex.EncodeToString(sum[:])
}

// Complete validates the token, applies the password policy and creates the
// admin with role admin. In the same transaction it marks setup completed and
// clears the token, so exactly one of concurrent calls succeeds and every later
// call returns ErrCompleted. Refused attempts are throttled and audited.
// Address must come from the trusted transport boundary.
func (s *Service) Complete(ctx context.Context, token string, admin Admin, ip netip.Addr) (store.User, error) {
	ip = ip.Unmap().WithZone("")
	if wait := s.limiter.RetryAfter(throttleKey, ip, s.opts.Now()); wait > 0 {
		if err := s.refused(ctx, ip, "throttled", false); err != nil {
			return store.User{}, err
		}
		return store.User{}, &ThrottledError{RetryAfter: wait}
	}
	required, err := s.Required(ctx)
	if err != nil {
		return store.User{}, err
	}
	if !required {
		return store.User{}, s.refusedWith(ctx, ip, "completed", ErrCompleted)
	}
	stored, err := settings.Value[string](ctx, s.opts.Settings, settings.SetupTokenHash)
	if err != nil {
		return store.User{}, err
	}
	// Both sides have the same fixed length when the token is well formed.
	if stored == "" || subtle.ConstantTimeCompare([]byte(digest(token)), []byte(stored)) != 1 {
		return store.User{}, s.refusedWith(ctx, ip, "token", ErrTokenInvalid)
	}
	if expired, err := s.expired(ctx); err != nil {
		return store.User{}, err
	} else if expired {
		return store.User{}, s.refusedWith(ctx, ip, "expired", ErrTokenInvalid)
	}
	email := ""
	if admin.Email != nil {
		email = *admin.Email
	}
	if err := password.Check(admin.Password, password.Account{Username: admin.Username, Email: email}); err != nil {
		return store.User{}, err
	}
	hash := s.opts.Hasher.Hash(admin.Password)

	var created store.User
	err = s.opts.Settings.Update(ctx, nil, func(tx *settings.Tx) error {
		// Writing the flag first takes the lock of its key, so a concurrent
		// completion waits here until this transaction ends. The check that
		// follows is a new statement and therefore sees a user committed by
		// the transaction that held the lock.
		if err := tx.Set(ctx, settings.SetupCompleted, true); err != nil {
			return err
		}
		if err := clearToken(ctx, tx); err != nil {
			return err
		}
		q := store.On(tx.DB)
		users, err := q.HasUsers(ctx)
		if err != nil {
			return err
		}
		if users {
			return ErrCompleted
		}
		created, err = q.CreateUser(ctx, store.NewUser{
			Username: admin.Username, DisplayName: admin.DisplayName, Email: admin.Email,
			PasswordHash: store.PasswordHash(hash), Locale: admin.Locale,
			Roles: []store.RoleAssignment{{Role: "admin"}},
		})
		if err != nil {
			return err
		}
		// Audited after the settings writes (see settings.Tx).
		return s.opts.Audit.WriteTx(ctx, tx.DB, audit.Record{
			ActorType: "user", ActorID: &created.ID, ActorName: created.Username,
			Action: ActionCompleted, TargetType: "user", TargetID: &created.ID,
			Outcome: "success", ClientIP: address(ip),
		})
	})
	if errors.Is(err, ErrCompleted) {
		return store.User{}, s.refusedWith(ctx, ip, "completed", ErrCompleted)
	}
	if err != nil {
		return store.User{}, err
	}
	s.limiter.Success(throttleKey)
	return created, nil
}

// expired reports whether the stored token is past its expiry time. A token
// without a readable expiry counts as expired: every start writes one.
func (s *Service) expired(ctx context.Context) (bool, error) {
	v, err := settings.Value[string](ctx, s.opts.Settings, settings.SetupTokenExpiresAt)
	if err != nil {
		return false, err
	}
	expires, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return true, nil
	}
	return !s.opts.Now().Before(expires), nil
}

func (s *Service) refusedWith(ctx context.Context, ip netip.Addr, reason string, refusal error) error {
	if err := s.refused(ctx, ip, reason, true); err != nil {
		return errors.Join(refusal, err)
	}
	return refusal
}

// refused audits a refused attempt and, unless it was already throttled,
// counts it for the limiter.
func (s *Service) refused(ctx context.Context, ip netip.Addr, reason string, count bool) error {
	if count {
		s.limiter.Failure(throttleKey, ip, s.opts.Now())
	}
	details, err := json.Marshal(map[string]string{"reason": reason})
	if err != nil {
		return err
	}
	return s.opts.Audit.Write(ctx, audit.Record{
		ActorType: "system", Action: ActionFailed, TargetType: "setup",
		Outcome: "denied", ClientIP: address(ip), Details: details,
	})
}

func address(ip netip.Addr) *netip.Addr {
	if !ip.IsValid() {
		return nil
	}
	return &ip
}
