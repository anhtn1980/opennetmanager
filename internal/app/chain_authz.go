package app

import (
	"context"
	"net/http"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
	"github.com/anhtn1980/opennetmanager/internal/authz"
	"github.com/anhtn1980/opennetmanager/internal/platform/settings"
)

func init() {
	RegisterMiddleware(Authorize, "authz", newAuthorization)
}

func newAuthorization(deps Deps) (Middleware, error) {
	table, err := authz.Load()
	if err != nil {
		return nil, err
	}
	problems, err := httpx.NewProblems(deps.Logger)
	if err != nil {
		return nil, err
	}
	viewerExport := func(ctx context.Context) (bool, error) {
		return settings.Value[bool](ctx, deps.Settings, settings.AuthViewerExport)
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			op, ok := RequestOperation(r)
			if !ok {
				problems.Write(w, r, &httpx.Problem{Code: httpx.CodeNotFound})
				return
			}
			var subject *authz.Subject
			if p, ok := AuthenticatedPrincipal(r); ok {
				subject = &authz.Subject{
					Roles: p.Roles, Scopes: p.Scopes, IsToken: p.IsToken,
					SteppedUp: PrincipalStepUpValid(p, time.Now()),
				}
			}
			decision, err := table.Check(r.Context(), op.Pattern, subject, viewerExport)
			if err != nil {
				problems.Fail(w, r, err)
				return
			}
			if decision != authz.Allow {
				problems.Write(w, r, &httpx.Problem{Code: httpx.Code(decision)})
				return
			}
			next.ServeHTTP(w, r)
		})
	}, nil
}
