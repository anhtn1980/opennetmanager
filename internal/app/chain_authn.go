package app

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"time"

	"github.com/google/uuid"

	"github.com/anhtn1980/opennetmanager/internal/api/authn"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
	"github.com/anhtn1980/opennetmanager/internal/auth/session"
	"github.com/anhtn1980/opennetmanager/internal/auth/store"
	"github.com/anhtn1980/opennetmanager/internal/auth/token"
)

func init() { RegisterMiddleware(Authenticate, "request-authentication", authenticationMiddleware) }

// AuthenticatedPrincipal returns the identity placed on the request by authn.
func AuthenticatedPrincipal(r *http.Request) (authn.Principal, bool) {
	return authn.FromContext(r.Context())
}

// PrincipalStepUpValid reports whether the cookie principal has recent step-up.
func PrincipalStepUpValid(p authn.Principal, now time.Time) bool {
	return !p.IsToken && session.StepUpValid(store.Session{StepUpAt: p.StepUpAt}, now)
}

func authenticationMiddleware(d Deps) (Middleware, error) {
	db := store.New(d.App)
	sessions, err := session.New(db, session.FromSettings(d.Settings), nil)
	if err != nil {
		return nil, err
	}
	// This middleware can verify existing tokens. The token issuance handler
	// builds its own service with the effective scope policy.
	tokens, err := token.New(db, func(context.Context, uuid.UUID, string) (bool, error) { return false, nil }, nil)
	if err != nil {
		return nil, err
	}
	problems, err := httpx.NewProblems(d.Logger)
	if err != nil {
		return nil, err
	}
	options := authn.Options{
		Permission: func(r *http.Request) (string, bool) {
			op, ok := RequestOperation(r)
			return op.Permission, ok
		},
		Cookie: func(ctx context.Context, raw string, _ netip.Addr) (authn.Principal, error) {
			row, err := sessions.Authenticate(ctx, raw)
			if errors.Is(err, session.ErrInactive) {
				return authn.Principal{}, authn.ErrUnauthenticated
			}
			if err != nil {
				return authn.Principal{}, err
			}
			user, err := db.GetUser(ctx, row.UserID)
			if errors.Is(err, store.ErrNotFound) || (err == nil && user.Status != store.StatusActive) {
				return authn.Principal{}, authn.ErrUnauthenticated
			}
			if err != nil {
				return authn.Principal{}, err
			}
			return authn.Principal{UserID: user.ID, Roles: roleNames(user), SessionID: session.PublicID(row.IDHash), StepUpAt: row.StepUpAt}, nil
		},
		Bearer: func(ctx context.Context, raw string, ip netip.Addr) (authn.Principal, error) {
			p, err := tokens.Authenticate(ctx, raw, ip)
			if errors.Is(err, token.ErrUnauthenticated) {
				return authn.Principal{}, authn.ErrUnauthenticated
			}
			if err != nil {
				return authn.Principal{}, err
			}
			return authn.Principal{UserID: p.User.ID, Roles: roleNames(p.User), Scopes: p.Scopes, IsToken: true, TokenID: p.TokenID}, nil
		},
		MarkBearer: WithBearerAuthentication,
		Reject: func(w http.ResponseWriter, r *http.Request, err error) {
			if errors.Is(err, authn.ErrUnauthenticated) {
				problems.Write(w, r, &httpx.Problem{Code: httpx.CodeUnauthenticated})
				return
			}
			problems.Fail(w, r, err)
		},
	}
	return options.Middleware, nil
}

func roleNames(user store.User) []string {
	roles := make([]string, 0, len(user.Roles))
	for _, role := range user.Roles {
		if role.SiteID == nil {
			roles = append(roles, role.Role)
		}
	}
	return roles
}
