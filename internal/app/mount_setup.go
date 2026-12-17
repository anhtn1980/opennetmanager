package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/anhtn1980/opennetmanager/internal/api/authn"
	authapi "github.com/anhtn1980/opennetmanager/internal/api/gen/auth"
	api "github.com/anhtn1980/opennetmanager/internal/api/gen/setup"
	handler "github.com/anhtn1980/opennetmanager/internal/api/handlers/setup"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/auth/password"
	"github.com/anhtn1980/opennetmanager/internal/auth/session"
	"github.com/anhtn1980/opennetmanager/internal/auth/setup"
	"github.com/anhtn1980/opennetmanager/internal/auth/store"
	"github.com/anhtn1980/opennetmanager/internal/authz"
	"github.com/anhtn1980/opennetmanager/internal/inventory"
	inventorystore "github.com/anhtn1980/opennetmanager/internal/inventory/store"
)

func init() {
	RegisterHandlers("setup", mountSetup)
	RegisterBackground("setup", startSetup, func(context.Context, BackgroundDeps) error { return nil })
}

// setupConsole receives the one-time setup notice: the server console, which
// the container runtime collects, and never the structured log (SEC-007).
var setupConsole io.Writer = os.Stderr

func newSetupService(d Deps) (*setup.Service, error) {
	hasher, err := password.NewHasher(password.DefaultParams())
	if err != nil {
		return nil, err
	}
	return setup.New(setup.Options{Settings: d.Settings, Store: store.New(d.App), Hasher: hasher, Audit: d.Audit, Console: setupConsole})
}

// startSetup runs once when the server starts serving. While no administrator
// exists it prints a new setup token to the console; afterwards it makes sure
// setup stays closed and prints nothing.
func startSetup(ctx context.Context, d BackgroundDeps) error {
	service, err := newSetupService(d.Deps)
	if err != nil {
		return err
	}
	return service.Start(ctx)
}

type setupOperations struct {
	service  *setup.Service
	sessions *session.Service
	sites    *inventorystore.Store
	audit    *audit.Writer
	me       *authOperations
	log      interface {
		ErrorContext(context.Context, string, ...any)
	}
}

func mountSetup(mux Mux, d Deps) {
	service, err := newSetupService(d)
	if err != nil {
		panic(err)
	}
	db := store.New(d.App)
	timeouts := session.FromSettings(d.Settings)
	sessions, err := session.New(db, timeouts, nil)
	if err != nil {
		panic(err)
	}
	permissions, err := authz.Load()
	if err != nil {
		panic(err)
	}
	problems, err := httpx.NewProblems(d.Logger)
	if err != nil {
		panic(err)
	}
	// Setup renames site #1 only; it never deletes a site, so the delete
	// guard answers "in use" for safety.
	inUse := func(context.Context, pgx.Tx, uuid.UUID) (bool, error) { return true, nil }
	s := &setupOperations{
		service: service, sessions: sessions, audit: d.Audit, log: d.Logger,
		sites: inventorystore.New(d.App, inUse),
		me:    &authOperations{settings: d.Settings, permissions: permissions, timeouts: timeouts},
	}
	handler.Mount(mux, handler.Handler{Problems: problems, Operations: handler.Operations{Status: s.status, Complete: s.complete}})
}

func (s *setupOperations) status(r *http.Request) (api.SetupStatus, error) {
	required, err := s.service.Required(r.Context())
	return api.SetupStatus{SetupRequired: required}, err
}

func setupField(pointer, code, message string) *httpx.Problem {
	return &httpx.Problem{Code: httpx.CodeValidationFailed, Errors: []httpx.FieldError{{Pointer: pointer, Code: code, Message: message}}}
}

// siteChanges checks the optional rename of site #1 before the token is used,
// so that a request that would fail here does not consume it.
func siteChanges(body api.SetupRequest) (*inventory.SiteChanges, error) {
	if body.Site == nil || (body.Site.Name == nil && body.Site.Timezone == nil) {
		return nil, nil
	}
	changes := &inventory.SiteChanges{Name: body.Site.Name, Timezone: body.Site.Timezone}
	if name := body.Site.Name; name != nil && strings.ContainsRune(*name, 0) {
		return nil, setupField("#/body/site/name", "invalid", "must not contain NUL characters")
	}
	if tz := body.Site.Timezone; tz != nil {
		if _, err := time.LoadLocation(*tz); err != nil || *tz == "" || *tz == "Local" {
			return nil, setupField("#/body/site/timezone", "invalid", "is not an IANA time zone name")
		}
	}
	return changes, nil
}

func (s *setupOperations) complete(r *http.Request, body api.SetupRequest) (api.Me, *http.Cookie, error) {
	ctx := r.Context()
	changes, err := siteChanges(body)
	if err != nil {
		return api.Me{}, nil, err
	}
	admin := setup.Admin{Username: body.Admin.Username, DisplayName: body.Admin.DisplayName, Password: passwordText(body.Admin.Password)}
	if body.Admin.Email != nil {
		email := string(*body.Admin.Email)
		admin.Email = &email
	}
	if body.Admin.Locale != nil {
		admin.Locale = string(*body.Admin.Locale)
	}
	ip := authIP(r)
	user, err := s.service.Complete(ctx, passwordText(body.SetupToken), admin, ip)
	if err != nil {
		return api.Me{}, nil, setupProblem(err)
	}
	if changes != nil {
		s.renameSite(ctx, r, user.ID, *changes)
	}
	row, cookie, err := s.sessions.Issue(ctx, user.ID, ip, r.UserAgent())
	if err != nil {
		// The administrator exists; the client logs in normally.
		return api.Me{}, nil, err
	}
	me, _, err := s.me.me(ctx, user, authn.Principal{UserID: user.ID, Roles: roleNames(user), SessionID: session.PublicID(row.IDHash)}, &row)
	if err != nil {
		return api.Me{}, nil, err
	}
	out, err := convertMe(me)
	if err != nil {
		return api.Me{}, nil, err
	}
	return out, cookie, nil
}

// renameSite applies the optional name and time zone of site #1, with its
// site.updated record in the same transaction. Setup has already succeeded
// when it runs, so a failure is logged and the site keeps its seeded values;
// the administrator can change them later.
func (s *setupOperations) renameSite(ctx context.Context, r *http.Request, admin uuid.UUID, changes inventory.SiteChanges) {
	err := s.sites.InTxWith(ctx, func(t inventory.Tx, tx pgx.Tx) error {
		site, err := inventory.UpdateSiteIn(ctx, t, inventory.DefaultSiteID, changes)
		if err != nil {
			return err
		}
		record := authEvent(r, admin, "site.updated", "success")
		record.TargetType, record.TargetID = "site", &site.ID
		return s.audit.WriteTx(ctx, tx, record)
	})
	if err != nil {
		s.log.ErrorContext(ctx, "setup could not rename site #1", "error_type", fmt.Sprintf("%T", err))
	}
}

// setupProblem maps the results of internal/auth/setup to problem codes. Any
// error not named here is answered as internal-error by the handler.
func setupProblem(err error) error {
	var throttled *setup.ThrottledError
	var policy *password.PolicyError
	var invalid *store.ValidationError
	// A refusal joined with a failed audit write is a server error, so an
	// attempt never passes unrecorded (SEC-040).
	var joined interface{ Unwrap() []error }
	if errors.As(err, &joined) {
		return err
	}
	switch {
	case errors.Is(err, setup.ErrCompleted):
		return &httpx.Problem{Code: httpx.CodeSetupCompleted}
	case errors.Is(err, setup.ErrTokenInvalid):
		return &httpx.Problem{Code: httpx.CodeSetupTokenInvalid}
	case errors.As(err, &throttled):
		seconds := int((throttled.RetryAfter + time.Second - 1) / time.Second)
		return &httpx.Problem{Code: httpx.CodeRateLimited, Extensions: map[string]any{handler.RetryAfterMember: seconds}}
	case errors.As(err, &policy):
		problem := &httpx.Problem{Code: httpx.CodePasswordPolicy}
		for _, reason := range policy.Reasons {
			problem.Errors = append(problem.Errors, httpx.FieldError{Pointer: "#/body/admin/password", Code: string(reason), Message: reason.Message()})
		}
		return problem
	case errors.As(err, &invalid):
		return setupField("#/body/admin/"+invalid.Field, "invalid", invalid.Reason)
	}
	return err
}

// convertMe turns the principal built for the auth group into the setup
// group's copy of the same schema.
func convertMe(in authapi.Me) (api.Me, error) {
	raw, err := json.Marshal(in)
	if err != nil {
		return api.Me{}, err
	}
	var out api.Me
	err = json.Unmarshal(raw, &out)
	return out, err
}
