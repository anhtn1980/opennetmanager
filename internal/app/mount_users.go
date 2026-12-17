package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	openapi "github.com/oapi-codegen/runtime/types"

	"github.com/anhtn1980/opennetmanager/internal/api/authn"
	api "github.com/anhtn1980/opennetmanager/internal/api/gen/users"
	handler "github.com/anhtn1980/opennetmanager/internal/api/handlers/users"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/auth/password"
	"github.com/anhtn1980/opennetmanager/internal/auth/session"
	"github.com/anhtn1980/opennetmanager/internal/auth/store"
	"github.com/anhtn1980/opennetmanager/internal/auth/throttle"
	"github.com/anhtn1980/opennetmanager/internal/authz"
)

func init() { RegisterHandlers("users", mountUsers) }

type usersOperations struct {
	db          *store.Store
	sessions    *session.Service
	timeouts    session.Timeouts
	hasher      *password.Hasher
	verify      *throttle.Verifier
	audit       *audit.Writer
	permissions *authz.Table
	cursor      *httpx.CursorCodec
}

func mountUsers(mux Mux, d Deps) {
	hasher, err := password.NewHasher(password.DefaultParams())
	if err != nil {
		panic(err)
	}
	verify, err := throttle.NewVerifier(hasher)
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
	u := &usersOperations{db: db, sessions: sessions, timeouts: timeouts, hasher: hasher, verify: verify,
		audit: d.Audit, permissions: permissions, cursor: httpx.NewRandomCursorCodec()}
	api.HandlerWithOptions(handler.Handler{Problems: problems, Operations: handler.Operations{
		Roles: u.roles, List: u.list, Create: u.create, Get: u.get, Update: u.update, Delete: u.remove,
		ReplaceRoles: u.replaceRoles, ResetPassword: u.resetPassword, Sessions: u.listSessions, RevokeSessions: u.revokeSessions,
	}}, api.StdHTTPServerOptions{BaseRouter: mux, ErrorHandlerFunc: problems.BindError})
}

// userEvent is an audit record of an administrator's action on a user.
func userEvent(r *http.Request, target uuid.UUID, action string) audit.Record {
	p, _ := AuthenticatedPrincipal(r)
	record := authEvent(r, p.UserID, action, "success")
	record.TargetType, record.TargetID = "user", &target
	return record
}

func usersUser(u store.User) api.User {
	out := api.User{CreatedAt: &u.CreatedAt, DisplayName: u.DisplayName, Id: &u.ID, LastLoginAt: u.LastLoginAt,
		Locale: api.Locale(u.Locale), MfaEnrolled: &u.MFAEnrolled, PasswordChangedAt: u.PasswordChangedAt,
		Roles: make([]api.RoleAssignment, 0, len(u.Roles)), Status: api.UserStatus(u.Status), UpdatedAt: &u.UpdatedAt, Username: u.Username}
	if u.Email != nil {
		email := openapi.Email(*u.Email)
		out.Email = &email
	}
	for _, r := range u.Roles {
		out.Roles = append(out.Roles, api.RoleAssignment{Role: api.RoleKey(r.Role), SiteId: r.SiteID})
	}
	return out
}

// usersProblem maps the errors of the store to the contract.
func usersProblem(err error) error {
	var invalid *store.ValidationError
	switch {
	case errors.Is(err, store.ErrNotFound):
		return &httpx.Problem{Code: httpx.CodeNotFound}
	case errors.Is(err, store.ErrUsernameTaken):
		return &httpx.Problem{Code: httpx.CodeConflict, Errors: []httpx.FieldError{{Pointer: "#/body/username", Code: "taken", Message: "is already used"}}}
	case errors.Is(err, store.ErrEmailTaken):
		return &httpx.Problem{Code: httpx.CodeConflict, Errors: []httpx.FieldError{{Pointer: "#/body/email", Code: "taken", Message: "is already used"}}}
	case errors.Is(err, store.ErrUnknownRole):
		return &httpx.Problem{Code: httpx.CodeValidationFailed, Errors: []httpx.FieldError{{Pointer: "#/body/roles", Code: "unknown-role", Message: "names a role that does not exist"}}}
	case errors.Is(err, store.ErrUnknownSite):
		return &httpx.Problem{Code: httpx.CodeValidationFailed, Errors: []httpx.FieldError{{Pointer: "#/body/roles", Code: "unknown-site", Message: "names a site that does not exist"}}}
	case errors.As(err, &invalid):
		return &httpx.Problem{Code: httpx.CodeValidationFailed, Errors: []httpx.FieldError{{Pointer: "#/body/" + invalid.Field, Code: "invalid", Message: invalid.Reason}}}
	}
	return err
}

// policyProblem applies the password policy to a new password.
func policyProblem(secret, pointer string, account password.Account) error {
	err := password.Check(secret, account)
	var policy *password.PolicyError
	if !errors.As(err, &policy) {
		return err
	}
	problem := &httpx.Problem{Code: httpx.CodePasswordPolicy}
	for _, reason := range policy.Reasons {
		problem.Errors = append(problem.Errors, httpx.FieldError{Pointer: pointer, Code: string(reason), Message: reason.Message()})
	}
	return problem
}

func (u *usersOperations) hash(ctx context.Context, secret string) (store.PasswordHash, error) {
	var hash store.PasswordHash
	err := u.verify.Admit(ctx, func(_ func(string, string) error) error {
		hash = store.PasswordHash(u.hasher.Hash(secret))
		return ctx.Err()
	})
	return hash, err
}

// keepAdmin takes the administrator lock before a change that may remove the
// last active administrator, and refuses the change afterwards if it did.
func keepAdmin(ctx context.Context, q *store.Queries, change func() error) error {
	if _, err := q.CountActiveAdmins(ctx); err != nil {
		return err
	}
	if err := change(); err != nil {
		return err
	}
	n, err := q.CountActiveAdmins(ctx)
	if err != nil {
		return err
	}
	if n == 0 {
		return &httpx.Problem{Code: httpx.CodeLastAdmin}
	}
	return nil
}

func ifMatch(r *http.Request) store.Precondition {
	return func(current store.User) error {
		return httpx.CheckIfMatch(r.Header, httpx.VersionETag(current.Version()))
	}
}

// endSessions ends the sessions of target. When the administrator acts on
// their own account with a session, that session gets a new id and stays, and
// the new cookie is returned (SEC-004).
func (u *usersOperations) endSessions(ctx context.Context, r *http.Request, q *store.Queries, target uuid.UUID) (*http.Cookie, error) {
	p, _ := AuthenticatedPrincipal(r)
	if target != p.UserID || p.IsToken {
		_, err := q.RevokeSessions(ctx, target)
		return nil, err
	}
	sessions, err := session.New(q, u.timeouts, nil)
	if err != nil {
		return nil, err
	}
	replacement, err := sessions.Rotate(ctx, authCookie(r))
	if err != nil {
		return nil, err
	}
	_, err = q.RevokeSessions(ctx, target, store.Hash(replacement.Value))
	return replacement, err
}

func (u *usersOperations) roles(r *http.Request) (api.RoleList, error) {
	ctx := r.Context()
	rows, err := u.db.ListRoles(ctx)
	if err != nil {
		return api.RoleList{}, err
	}
	never := func(context.Context) (bool, error) { return false, nil }
	out := api.RoleList{Items: make([]api.Role, 0, len(rows))}
	for _, role := range rows {
		// The permissions come from the catalogue in code, which the server
		// enforces, not from the informational column (SPEC-001 §4.3).
		grants, err := u.permissions.EffectivePermissions(ctx, authz.Subject{Roles: []string{role.Key}}, never)
		if err != nil {
			return api.RoleList{}, err
		}
		item := api.Role{Key: api.RoleKey(role.Key), Description: role.Description, Permissions: make([]api.Permission, 0, len(grants))}
		for _, g := range grants {
			item.Permissions = append(item.Permissions, api.Permission(g))
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

type userCursor struct{ ID uuid.UUID }

func (u *usersOperations) list(r *http.Request, params api.ListUsersParams) (api.UserPage, error) {
	limit, err := httpx.ParseLimit(r.URL.Query())
	if err != nil {
		return api.UserPage{}, err
	}
	query := store.UserQuery{Limit: limit + 1}
	if params.Q != nil {
		query.Search = *params.Q
	}
	if params.Status != nil {
		query.Status = store.Status(*params.Status)
	}
	if params.Role != nil {
		query.Role = string(*params.Role)
	}
	if params.Sort != nil {
		query.Sort = store.UserSort(*params.Sort)
	}
	scope := httpx.CursorScope(r)
	if params.Cursor != nil {
		var from userCursor
		if err := u.cursor.Decode(scope, *params.Cursor, &from); err != nil {
			return api.UserPage{}, err
		}
		query.After = &from.ID
	}
	rows, err := u.db.ListUsers(r.Context(), query)
	if err != nil {
		return api.UserPage{}, usersProblem(err)
	}
	out := api.UserPage{Items: make([]api.User, 0, min(limit, len(rows))), Page: api.PageInfo{Limit: limit}}
	if len(rows) > limit {
		next, err := u.cursor.Encode(scope, userCursor{ID: rows[limit-1].ID})
		if err != nil {
			return api.UserPage{}, err
		}
		out.Page.NextCursor = &next
		rows = rows[:limit]
	}
	for _, row := range rows {
		out.Items = append(out.Items, usersUser(row))
	}
	return out, nil
}

func assignments(in []api.RoleAssignment) []store.RoleAssignment {
	out := make([]store.RoleAssignment, 0, len(in))
	for _, a := range in {
		out = append(out, store.RoleAssignment{Role: string(a.Role), SiteID: a.SiteId})
	}
	return out
}

func (u *usersOperations) create(r *http.Request, body api.UserCreate) (api.User, string, error) {
	var email *string
	if body.Email != nil {
		address := string(*body.Email)
		email = &address
	}
	secret := passwordText(body.Password)
	if err := policyProblem(secret, "#/body/password", password.Account{Username: body.Username, Email: passwordText(email)}); err != nil {
		return api.User{}, "", err
	}
	ctx := r.Context()
	hash, err := u.hash(ctx, secret)
	if err != nil {
		return api.User{}, "", err
	}
	n := store.NewUser{Username: body.Username, DisplayName: body.DisplayName, Email: email, PasswordHash: hash, Roles: assignments(body.Roles)}
	if body.Locale != nil {
		n.Locale = string(*body.Locale)
	}
	var user store.User
	err = u.db.InTx(ctx, func(q *store.Queries, tx pgx.Tx) error {
		created, err := q.CreateUser(ctx, n)
		if err != nil {
			return err
		}
		user = created
		return u.audit.WriteTx(ctx, tx, userEvent(r, created.ID, "user.created"))
	})
	if err != nil {
		return api.User{}, "", usersProblem(err)
	}
	return usersUser(user), httpx.VersionETag(user.Version()), nil
}

func (u *usersOperations) get(r *http.Request, id openapi.UUID) (api.User, string, error) {
	user, err := u.db.GetUser(r.Context(), id)
	if err != nil {
		return api.User{}, "", usersProblem(err)
	}
	return usersUser(user), httpx.VersionETag(user.Version()), nil
}

func (u *usersOperations) update(r *http.Request, id openapi.UUID, body api.UserUpdate) (api.User, string, error) {
	changes := store.UserChanges{DisplayName: body.DisplayName, SetEmail: len(body.Email) > 0}
	if body.Locale != nil {
		locale := string(*body.Locale)
		changes.Locale = &locale
	}
	if changes.SetEmail {
		if err := json.Unmarshal(body.Email, &changes.Email); err != nil {
			return api.User{}, "", &httpx.Problem{Code: httpx.CodeInvalidRequest}
		}
	}
	disable := false
	if body.Status != nil {
		status := store.Status(*body.Status)
		changes.Status = &status
		disable = status == store.StatusDisabled
	}
	ctx := r.Context()
	var user store.User
	err := u.db.InTx(ctx, func(q *store.Queries, tx pgx.Tx) error {
		err := keepAdmin(ctx, q, func() error {
			updated, err := q.UpdateUser(ctx, id, changes, ifMatch(r))
			user = updated
			return err
		})
		if err != nil {
			return err
		}
		if disable {
			// A disabled user keeps no way in (SPEC-005: updateUser).
			if _, err := q.RevokeSessions(ctx, id); err != nil {
				return err
			}
			if _, err := q.RevokeTokens(ctx, id, time.Now()); err != nil {
				return err
			}
		}
		return u.audit.WriteTx(ctx, tx, userEvent(r, id, "user.updated"))
	})
	if err != nil {
		return api.User{}, "", usersProblem(err)
	}
	return usersUser(user), httpx.VersionETag(user.Version()), nil
}

func (u *usersOperations) remove(r *http.Request, id openapi.UUID) error {
	ctx := r.Context()
	err := u.db.InTx(ctx, func(q *store.Queries, tx pgx.Tx) error {
		// The store ends the sessions and revokes the tokens of the user.
		if err := keepAdmin(ctx, q, func() error { return q.DeleteUser(ctx, id, ifMatch(r)) }); err != nil {
			return err
		}
		return u.audit.WriteTx(ctx, tx, userEvent(r, id, "user.deleted"))
	})
	return usersProblem(err)
}

func (u *usersOperations) replaceRoles(r *http.Request, id openapi.UUID, body api.RoleAssignmentsReplace) (api.User, string, *http.Cookie, error) {
	ctx := r.Context()
	var user store.User
	var cookie *http.Cookie
	err := u.db.InTx(ctx, func(q *store.Queries, tx pgx.Tx) error {
		err := keepAdmin(ctx, q, func() error {
			updated, err := q.ReplaceRoles(ctx, id, assignments(body.Roles), ifMatch(r))
			user = updated
			return err
		})
		if err != nil {
			return err
		}
		// A change of privileges ends the sessions that carried the old ones
		// (SEC-004).
		if cookie, err = u.endSessions(ctx, r, q, id); err != nil {
			return err
		}
		return u.audit.WriteTx(ctx, tx, userEvent(r, id, "user.roles_changed"))
	})
	if err != nil {
		return api.User{}, "", nil, usersProblem(err)
	}
	return usersUser(user), httpx.VersionETag(user.Version()), cookie, nil
}

func (u *usersOperations) resetPassword(r *http.Request, id openapi.UUID, body api.PasswordResetRequest) (*http.Cookie, error) {
	ctx := r.Context()
	target, err := u.db.GetUser(ctx, id)
	if err != nil {
		return nil, usersProblem(err)
	}
	secret := passwordText(body.NewPassword)
	if err := policyProblem(secret, "#/body/new_password", password.Account{Username: target.Username, Email: passwordText(target.Email)}); err != nil {
		return nil, err
	}
	hash, err := u.hash(ctx, secret)
	if err != nil {
		return nil, err
	}
	revoke := body.RevokeSessions == nil || *body.RevokeSessions
	var cookie *http.Cookie
	err = u.db.InTx(ctx, func(q *store.Queries, tx pgx.Tx) error {
		if _, err := q.SetPassword(ctx, id, hash); err != nil {
			return err
		}
		if revoke {
			var err error
			if cookie, err = u.endSessions(ctx, r, q, id); err != nil {
				return err
			}
		}
		return u.audit.WriteTx(ctx, tx, userEvent(r, id, "user.password_reset"))
	})
	if err != nil {
		return nil, usersProblem(err)
	}
	return cookie, nil
}

func (u *usersOperations) listSessions(r *http.Request, id openapi.UUID, params api.ListUserSessionsParams) (api.SessionPage, error) {
	ctx := r.Context()
	if _, err := u.db.GetUser(ctx, id); err != nil {
		return api.SessionPage{}, usersProblem(err)
	}
	p, _ := AuthenticatedPrincipal(r)
	scope := id.String() + " " + httpx.CursorScope(r)
	limit, err := httpx.ParseLimit(r.URL.Query())
	if err != nil {
		return api.SessionPage{}, err
	}
	var after *store.SessionPosition
	if params.Cursor != nil {
		var from sessionCursor
		if err := u.cursor.Decode(scope, *params.Cursor, &from); err != nil {
			return api.SessionPage{}, err
		}
		raw, err := base64.RawURLEncoding.Strict().DecodeString(from.ID)
		if err != nil {
			return api.SessionPage{}, &httpx.Problem{Code: httpx.CodeInvalidRequest}
		}
		hash, err := store.DigestFromBytes(raw)
		if err != nil {
			return api.SessionPage{}, &httpx.Problem{Code: httpx.CodeInvalidRequest}
		}
		after = &store.SessionPosition{IDHash: hash, CreatedAt: from.CreatedAt}
	}
	rows, err := u.sessions.List(ctx, id, after, limit+1)
	if err != nil {
		return api.SessionPage{}, err
	}
	out := api.SessionPage{Items: make([]api.Session, 0, min(limit, len(rows))), Page: api.PageInfo{Limit: limit}}
	if len(rows) > limit {
		last := rows[limit-1]
		next, err := u.cursor.Encode(scope, sessionCursor{ID: session.PublicID(last.IDHash), CreatedAt: last.CreatedAt})
		if err != nil {
			return api.SessionPage{}, err
		}
		out.Page.NextCursor = &next
		rows = rows[:limit]
	}
	for _, row := range rows {
		out.Items = append(out.Items, usersSession(row, p))
	}
	return out, nil
}

func usersSession(row store.Session, p authn.Principal) api.Session {
	id := session.PublicID(row.IDHash)
	item := api.Session{Id: id, UserId: row.UserID, CreatedAt: row.CreatedAt, ExpiresAt: row.ExpiresAt, LastSeenAt: row.LastSeenAt, Current: id == p.SessionID}
	if row.ClientIP.IsValid() {
		ip := row.ClientIP.String()
		item.ClientIp = &ip
	}
	if row.UserAgent != "" {
		item.UserAgent = &row.UserAgent
	}
	return item
}

func (u *usersOperations) revokeSessions(r *http.Request, id openapi.UUID) (*http.Cookie, error) {
	ctx := r.Context()
	p, _ := AuthenticatedPrincipal(r)
	err := u.db.InTx(ctx, func(q *store.Queries, tx pgx.Tx) error {
		if _, err := q.GetUser(ctx, id); err != nil {
			return err
		}
		if _, err := q.RevokeSessions(ctx, id); err != nil {
			return err
		}
		return u.audit.WriteTx(ctx, tx, userEvent(r, id, "auth.session_revoked"))
	})
	if err != nil {
		return nil, usersProblem(err)
	}
	if id == p.UserID && !p.IsToken {
		// The administrator ended their own session too.
		return session.ClearCookie(), nil
	}
	return nil, nil
}
