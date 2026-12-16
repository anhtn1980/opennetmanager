package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	openapi "github.com/oapi-codegen/runtime/types"

	"github.com/anhtn1980/opennetmanager/internal/api/authn"
	api "github.com/anhtn1980/opennetmanager/internal/api/gen/auth"
	handler "github.com/anhtn1980/opennetmanager/internal/api/handlers/auth"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/auth/password"
	"github.com/anhtn1980/opennetmanager/internal/auth/session"
	"github.com/anhtn1980/opennetmanager/internal/auth/store"
	"github.com/anhtn1980/opennetmanager/internal/auth/throttle"
	"github.com/anhtn1980/opennetmanager/internal/authz"
	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
	"github.com/anhtn1980/opennetmanager/internal/platform/settings"
)

func init() { RegisterHandlers("auth", mountAuth) }

type authOperations struct {
	db          *store.Store
	sessions    *session.Service
	login       *session.LoginService
	timeouts    session.Timeouts
	hasher      *password.Hasher
	verify      *throttle.Verifier
	reauth      throttle.Limiter
	audit       *audit.Writer
	security    *metrics.Security
	settings    *settings.Service
	permissions *authz.Table
	cursor      *httpx.CursorCodec
}

func mountAuth(mux Mux, d Deps) {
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
	security, err := d.Metrics.Security()
	if err != nil {
		panic(err)
	}
	login, err := session.NewLoginService(sessions, db, verify, d.Audit, security)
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
	a := &authOperations{db: db, sessions: sessions, login: login, timeouts: timeouts, hasher: hasher, verify: verify, audit: d.Audit, security: security, settings: d.Settings, permissions: permissions, cursor: httpx.NewRandomCursorCodec()}
	api.HandlerWithOptions(handler.Handler{Problems: problems, Operations: handler.Operations{
		Login: a.logIn, Logout: a.logOut, Me: a.getMe, UpdateMe: a.updateMe, Password: a.changePassword, Sessions: a.listSessions, RevokeSession: a.revokeSession, StepUp: a.stepUp,
	}}, api.StdHTTPServerOptions{BaseRouter: mux, ErrorHandlerFunc: problems.BindError})
}

func authProblem(code httpx.Code) error { return &httpx.Problem{Code: code} }

func authPrincipal(r *http.Request) (authn.Principal, error) {
	p, ok := AuthenticatedPrincipal(r)
	if !ok {
		return authn.Principal{}, authProblem(httpx.CodeUnauthenticated)
	}
	return p, nil
}

func authCookie(r *http.Request) string {
	cookies := r.CookiesNamed(session.CookieName)
	if len(cookies) != 1 {
		return ""
	}
	return cookies[0].Value
}

func authIP(r *http.Request) netip.Addr {
	peer, _ := netip.ParseAddrPort(r.RemoteAddr)
	return peer.Addr().Unmap().WithZone("")
}

func passwordText(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (a *authOperations) logIn(r *http.Request, body api.LoginRequest) (api.Me, string, *http.Cookie, error) {
	ctx := r.Context()
	row, cookie, err := a.login.Login(ctx, body.Username, passwordText(body.Password), authIP(r), r.UserAgent())
	if errors.Is(err, session.ErrLoginFailed) {
		err = authProblem(httpx.CodeLoginFailed)
	}
	if err != nil {
		return api.Me{}, "", nil, err
	}
	user, err := a.db.GetUser(ctx, row.UserID)
	if err != nil {
		return api.Me{}, "", nil, a.abandonSession(ctx, row, err)
	}
	me, etag, err := a.me(ctx, user, authn.Principal{UserID: user.ID, Roles: roleNames(user)}, &row)
	if err != nil {
		return api.Me{}, "", nil, a.abandonSession(ctx, row, err)
	}
	err = a.db.InTx(ctx, func(q *store.Queries, tx pgx.Tx) error {
		if old := authCookie(r); old != "" {
			id := store.Hash(old)
			previous, err := q.GetSession(ctx, id, time.Now().UTC())
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return err
			}
			if err == nil {
				if err := q.RevokeSession(ctx, previous.UserID, id); err != nil && !errors.Is(err, store.ErrNotFound) {
					return err
				}
			}
		}
		return a.audit.WriteTx(ctx, tx, authEvent(r, row.UserID, "auth.login", "success"))
	})
	if err != nil {
		return api.Me{}, "", nil, a.abandonSession(ctx, row, err)
	}
	return me, etag, cookie, nil
}

// The response must never expose a session whose success event failed.
func (a *authOperations) abandonSession(ctx context.Context, row store.Session, cause error) error {
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	err := a.db.RevokeSession(cleanup, row.UserID, row.IDHash)
	if errors.Is(err, store.ErrNotFound) {
		return cause
	}
	return errors.Join(cause, err)
}

func authEvent(r *http.Request, user uuid.UUID, action, outcome string) audit.Record {
	record := audit.Record{ActorType: "user", ActorID: &user, Action: action, Outcome: outcome}
	if ip := authIP(r); ip.IsValid() {
		record.ClientIP = &ip
	}
	if p, ok := AuthenticatedPrincipal(r); ok && p.IsToken {
		record.ActorType, record.ActorID = "api_token", &p.TokenID
	}
	return record
}

func (a *authOperations) logOut(r *http.Request) (*http.Cookie, error) {
	p, err := authPrincipal(r)
	if err != nil {
		return nil, err
	}
	if p.IsToken {
		return nil, authProblem(httpx.CodePermissionDenied)
	}
	ctx := r.Context()
	err = a.db.InTx(ctx, func(q *store.Queries, tx pgx.Tx) error {
		err := q.RevokeSession(ctx, p.UserID, store.Hash(authCookie(r)))
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return err
		}
		return a.audit.WriteTx(ctx, tx, authEvent(r, p.UserID, "auth.logout", "success"))
	})
	if err != nil {
		return nil, err
	}
	return session.ClearCookie(), nil
}

func (a *authOperations) getMe(r *http.Request) (api.Me, string, error) {
	p, err := authPrincipal(r)
	if err != nil {
		return api.Me{}, "", err
	}
	user, err := a.db.GetUser(r.Context(), p.UserID)
	if err != nil {
		return api.Me{}, "", err
	}
	row, err := a.currentSession(r, p)
	if err != nil {
		return api.Me{}, "", err
	}
	return a.me(r.Context(), user, p, row)
}

func (a *authOperations) currentSession(r *http.Request, p authn.Principal) (*store.Session, error) {
	if p.IsToken {
		return nil, nil
	}
	row, err := a.db.GetSession(r.Context(), store.Hash(authCookie(r)), time.Now().UTC())
	if errors.Is(err, store.ErrNotFound) {
		return nil, authProblem(httpx.CodeUnauthenticated)
	}
	if err != nil {
		return nil, err
	}
	if row.UserID != p.UserID {
		return nil, authProblem(httpx.CodeUnauthenticated)
	}
	return &row, nil
}

func (a *authOperations) me(ctx context.Context, user store.User, p authn.Principal, row *store.Session) (api.Me, string, error) {
	grants, err := a.permissions.EffectivePermissions(ctx, authz.Subject{Roles: roleNames(user), Scopes: p.Scopes, IsToken: p.IsToken}, func(ctx context.Context) (bool, error) {
		return settings.Value[bool](ctx, a.settings, settings.AuthViewerExport)
	})
	if err != nil {
		return api.Me{}, "", err
	}
	out := api.Me{AuthMethod: api.MeAuthMethodSession, Permissions: make([]api.Permission, 0, len(grants)), User: authUser(user)}
	for _, permission := range grants {
		out.Permissions = append(out.Permissions, api.Permission(permission))
	}
	if p.IsToken {
		out.AuthMethod, out.TokenId = api.MeAuthMethodApiToken, &p.TokenID
	} else {
		idle, absolute, err := a.timeouts(ctx)
		if err != nil {
			return api.Me{}, "", err
		}
		expires := row.ExpiresAt
		if upper := row.CreatedAt.Add(absolute); upper.Before(expires) {
			expires = upper
		}
		info := &api.SessionInfo{CreatedAt: row.CreatedAt, ExpiresAt: expires, Id: session.PublicID(row.IDHash), IdleExpiresAt: row.LastSeenAt.Add(idle), LastSeenAt: row.LastSeenAt, MfaPassed: row.MFAPassed}
		if row.StepUpAt != nil {
			until := row.StepUpAt.Add(5 * time.Minute)
			info.StepUpUntil = &until
		}
		out.Session = info
	}
	return out, httpx.VersionETag(user.Version()), nil
}

func authUser(u store.User) api.User {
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

func (a *authOperations) updateMe(r *http.Request, body api.MeUpdate) (api.Me, string, error) {
	p, err := authPrincipal(r)
	if err != nil {
		return api.Me{}, "", err
	}
	changes := store.UserChanges{DisplayName: body.DisplayName, SetEmail: len(body.Email) > 0}
	if body.Locale != nil {
		locale := string(*body.Locale)
		changes.Locale = &locale
	}
	if changes.SetEmail {
		if err := json.Unmarshal(body.Email, &changes.Email); err != nil {
			return api.Me{}, "", authProblem(httpx.CodeInvalidRequest)
		}
	}
	ctx := r.Context()
	var user store.User
	err = a.db.InTx(ctx, func(q *store.Queries, tx pgx.Tx) error {
		updated, err := q.UpdateUser(ctx, p.UserID, changes, func(current store.User) error {
			return httpx.CheckIfMatch(r.Header, httpx.VersionETag(current.Version()))
		})
		if err != nil {
			return err
		}
		user = updated
		return a.audit.WriteTx(ctx, tx, authEvent(r, p.UserID, "user.updated", "success"))
	})
	if err != nil {
		return api.Me{}, "", err
	}
	row, err := a.currentSession(r, p)
	if err != nil {
		return api.Me{}, "", err
	}
	return a.me(ctx, user, p, row)
}

func (a *authOperations) checkPassword(r *http.Request, p authn.Principal, secret, action string) (store.Credentials, error) {
	if p.IsToken {
		return store.Credentials{}, authProblem(httpx.CodeStepUpNotAvailable)
	}
	ctx := r.Context()
	credentials, err := a.db.CredentialsByID(ctx, p.UserID)
	if errors.Is(err, store.ErrNotFound) {
		return store.Credentials{}, authProblem(httpx.CodeUnauthenticated)
	}
	if err != nil {
		return store.Credentials{}, err
	}
	username, ip := credentials.User.Username, authIP(r)
	throttled := false
	err = a.verify.Admit(ctx, func(check func(string, string) error) error {
		if a.reauth.RetryAfter(username, ip, time.Now()) > 0 {
			throttled = true
			return authProblem(httpx.CodeRateLimited)
		}
		verifyErr := check(secret, string(credentials.PasswordHash))
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if verifyErr != nil || credentials.PasswordHash == "" || credentials.User.Status != store.StatusActive {
			a.reauth.Failure(username, ip, time.Now())
			return authProblem(httpx.CodeLoginFailed)
		}
		return nil
	})
	if err == nil {
		a.reauth.Success(username)
		return credentials, nil
	}
	if ctx.Err() != nil {
		return store.Credentials{}, ctx.Err()
	}
	if throttled {
		a.security.AuthThrottled.Inc()
	} else {
		a.security.AuthLoginFailures.Inc()
	}
	record := authEvent(r, p.UserID, action, "denied")
	if throttled {
		record.Details = json.RawMessage(`{"throttled":true}`)
	}
	if auditErr := a.audit.Write(ctx, record); auditErr != nil {
		return store.Credentials{}, auditErr
	}
	return store.Credentials{}, err
}

func (a *authOperations) stepUp(r *http.Request, body api.StepUpRequest) (time.Time, error) {
	p, err := authPrincipal(r)
	if err != nil {
		return time.Time{}, err
	}
	cred, err := a.checkPassword(r, p, passwordText(body.Password), "auth.step_up")
	if err != nil {
		return time.Time{}, err
	}
	ctx := r.Context()
	now := time.Now().UTC().Truncate(time.Microsecond)
	err = a.db.WithVerifiedUser(ctx, p.UserID, cred.PasswordHash, func(q *store.Queries, tx pgx.Tx) error {
		if err := q.MarkStepUp(ctx, store.Hash(authCookie(r)), now); err != nil {
			return err
		}
		return a.audit.WriteTx(ctx, tx, authEvent(r, p.UserID, "auth.step_up", "success"))
	})
	if errors.Is(err, store.ErrNotFound) {
		err = authProblem(httpx.CodeUnauthenticated)
	}
	return now.Add(5 * time.Minute), err
}

func (a *authOperations) changePassword(r *http.Request, body api.PasswordChangeRequest) (*http.Cookie, error) {
	p, err := authPrincipal(r)
	if err != nil {
		return nil, err
	}
	cred, err := a.checkPassword(r, p, passwordText(body.CurrentPassword), "auth.password_changed")
	if err != nil {
		return nil, err
	}
	newSecret := passwordText(body.NewPassword)
	if err := password.Check(newSecret, password.Account{Username: cred.User.Username, Email: passwordText(cred.User.Email)}); err != nil {
		var policy *password.PolicyError
		if !errors.As(err, &policy) {
			return nil, err
		}
		problem := &httpx.Problem{Code: httpx.CodePasswordPolicy}
		for _, reason := range policy.Reasons {
			problem.Errors = append(problem.Errors, httpx.FieldError{Pointer: "#/body/new_password", Code: string(reason), Message: reason.Message()})
		}
		return nil, problem
	}
	ctx := r.Context()
	var hash store.PasswordHash
	err = a.verify.Admit(ctx, func(_ func(string, string) error) error {
		hash = store.PasswordHash(a.hasher.Hash(newSecret))
		return ctx.Err()
	})
	if err != nil {
		return nil, err
	}
	idle, absolute, err := a.timeouts(ctx)
	if err != nil {
		return nil, err
	}
	var replacement *http.Cookie
	err = a.db.WithVerifiedUser(ctx, p.UserID, cred.PasswordHash, func(q *store.Queries, tx pgx.Tx) error {
		sessions, err := session.New(q, func(context.Context) (time.Duration, time.Duration, error) { return idle, absolute, nil }, nil)
		if err != nil {
			return err
		}
		replacement, err = sessions.Rotate(ctx, authCookie(r))
		if err != nil {
			return err
		}
		if _, err := q.SetPassword(ctx, p.UserID, hash); err != nil {
			return err
		}
		if _, err := q.RevokeSessions(ctx, p.UserID, store.Hash(replacement.Value)); err != nil {
			return err
		}
		return a.audit.WriteTx(ctx, tx, authEvent(r, p.UserID, "auth.password_changed", "success"))
	})
	if errors.Is(err, store.ErrNotFound) || errors.Is(err, session.ErrInactive) {
		err = authProblem(httpx.CodeUnauthenticated)
	}
	if err != nil {
		return nil, err
	}
	return replacement, nil
}

type sessionCursor struct {
	ID        string
	CreatedAt time.Time
}

func (a *authOperations) listSessions(r *http.Request, params api.ListOwnSessionsParams) (api.SessionPage, error) {
	p, err := authPrincipal(r)
	if err != nil {
		return api.SessionPage{}, err
	}
	scope := p.UserID.String() + " " + httpx.CursorScope(r)
	limit, err := httpx.ParseLimit(r.URL.Query())
	if err != nil {
		return api.SessionPage{}, err
	}
	var after *store.SessionPosition
	if params.Cursor != nil {
		var from sessionCursor
		if err := a.cursor.Decode(scope, string(*params.Cursor), &from); err != nil {
			return api.SessionPage{}, err
		}
		raw, err := base64.RawURLEncoding.Strict().DecodeString(from.ID)
		if err != nil {
			return api.SessionPage{}, authProblem(httpx.CodeInvalidRequest)
		}
		hash, err := store.DigestFromBytes(raw)
		if err != nil {
			return api.SessionPage{}, authProblem(httpx.CodeInvalidRequest)
		}
		after = &store.SessionPosition{IDHash: hash, CreatedAt: from.CreatedAt}
	}
	rows, err := a.sessions.List(r.Context(), p.UserID, after, limit+1)
	if err != nil {
		return api.SessionPage{}, err
	}
	out := api.SessionPage{Items: make([]api.Session, 0, min(limit, len(rows))), Page: api.PageInfo{Limit: limit}}
	if len(rows) > limit {
		last := rows[limit-1]
		next, err := a.cursor.Encode(scope, sessionCursor{ID: session.PublicID(last.IDHash), CreatedAt: last.CreatedAt})
		if err != nil {
			return api.SessionPage{}, err
		}
		out.Page.NextCursor = &next
		rows = rows[:limit]
	}
	for _, row := range rows {
		id := session.PublicID(row.IDHash)
		item := api.Session{Id: id, UserId: row.UserID, CreatedAt: row.CreatedAt, ExpiresAt: row.ExpiresAt, LastSeenAt: row.LastSeenAt, Current: id == p.SessionID}
		if row.ClientIP.IsValid() {
			ip := row.ClientIP.String()
			item.ClientIp = &ip
		}
		if row.UserAgent != "" {
			item.UserAgent = &row.UserAgent
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func (a *authOperations) revokeSession(r *http.Request, id string) (*http.Cookie, error) {
	p, err := authPrincipal(r)
	if err != nil {
		return nil, err
	}
	ctx := r.Context()
	err = a.db.InTx(ctx, func(q *store.Queries, tx pgx.Tx) error {
		sessions, err := session.New(q, a.timeouts, nil)
		if err != nil {
			return err
		}
		if err := sessions.Revoke(ctx, p.UserID, id); err != nil {
			return err
		}
		return a.audit.WriteTx(ctx, tx, authEvent(r, p.UserID, "auth.session_revoked", "success"))
	})
	if errors.Is(err, store.ErrNotFound) {
		return nil, authProblem(httpx.CodeNotFound)
	}
	if err != nil {
		return nil, err
	}
	if id == p.SessionID {
		return session.ClearCookie(), nil
	}
	return nil, nil
}
