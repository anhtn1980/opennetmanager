package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	openapi "github.com/oapi-codegen/runtime/types"

	api "github.com/anhtn1980/opennetmanager/internal/api/gen/tokens"
	handler "github.com/anhtn1980/opennetmanager/internal/api/handlers/tokens"
	"github.com/anhtn1980/opennetmanager/internal/api/httpx"
	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/auth/store"
	"github.com/anhtn1980/opennetmanager/internal/auth/token"
	"github.com/anhtn1980/opennetmanager/internal/authz"
	"github.com/anhtn1980/opennetmanager/internal/platform/settings"
)

func init() { RegisterHandlers("tokens", mountTokens) }

type tokensOperations struct {
	db          *store.Store
	audit       *audit.Writer
	settings    *settings.Service
	permissions *authz.Table
	cursor      *httpx.CursorCodec
	now         func() time.Time
}

func mountTokens(mux Mux, d Deps) {
	permissions, err := authz.Load()
	if err != nil {
		panic(err)
	}
	problems, err := httpx.NewProblems(d.Logger)
	if err != nil {
		panic(err)
	}
	t := &tokensOperations{db: store.New(d.App), audit: d.Audit, settings: d.Settings, permissions: permissions,
		cursor: httpx.NewRandomCursorCodec(), now: time.Now}
	api.HandlerWithOptions(handler.Handler{Problems: problems, Operations: handler.Operations{
		ListOwn: t.listOwn, CreateOwn: t.createOwn, RevokeOwn: t.revokeOwn, ListAll: t.listAll, RevokeAny: t.revokeAny,
	}}, api.StdHTTPServerOptions{BaseRouter: mux, ErrorHandlerFunc: problems.BindError})
}

// tokenCursor is the position of a page of tokens; ids follow creation order.
type tokenCursor struct {
	ID uuid.UUID `json:"i"`
}

// tokenDetails is all an audit record says about a token. The value, its
// hash and its display prefix stay out (SEC-006, SEC-040).
type tokenDetails struct {
	Name   string   `json:"name"`
	Owner  string   `json:"owner"`
	Scopes []string `json:"scopes,omitempty"`
}

func tokenEvent(r *http.Request, row store.Token, action string, scopes bool) (audit.Record, error) {
	p, _ := AuthenticatedPrincipal(r)
	record := authEvent(r, p.UserID, action, "success")
	record.TargetType, record.TargetID = "api_token", &row.ID
	d := tokenDetails{Name: row.Name, Owner: row.UserID.String()}
	if scopes {
		d.Scopes = row.Scopes
	}
	details, err := json.Marshal(d)
	record.Details = details
	return record, err
}

// apiToken is the public description of a token, without its value.
func apiToken(t store.Token) api.ApiToken {
	out := api.ApiToken{CreatedAt: &t.CreatedAt, Id: &t.ID, LastUsedAt: t.LastUsedAt, Name: t.Name, Prefix: &t.Prefix,
		RevokedAt: t.RevokedAt, Scopes: make([]api.Permission, 0, len(t.Scopes)), UserId: &t.UserID}
	if t.ExpiresAt != nil {
		out.ExpiresAt = *t.ExpiresAt
	}
	if t.LastUsedIP.IsValid() {
		ip := t.LastUsedIP.String()
		out.LastUsedIp = &ip
	}
	for _, s := range t.Scopes {
		out.Scopes = append(out.Scopes, api.Permission(s))
	}
	return out
}

// tokensProblem maps the errors of the token service and store to the contract.
func tokensProblem(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound):
		return &httpx.Problem{Code: httpx.CodeNotFound}
	case errors.Is(err, store.ErrTokenNameTaken):
		return &httpx.Problem{Code: httpx.CodeConflict, Errors: []httpx.FieldError{{Pointer: "#/body/name", Code: "taken", Message: "is already used by an active token"}}}
	case errors.Is(err, token.ErrInvalidExpiry):
		return &httpx.Problem{Code: httpx.CodeValidationFailed, Errors: []httpx.FieldError{{Pointer: "#/body/expires_at", Code: "range", Message: "must be in the future and at most 365 days ahead"}}}
	case errors.Is(err, token.ErrPermissionDenied):
		return &httpx.Problem{Code: httpx.CodeValidationFailed, Errors: []httpx.FieldError{{Pointer: "#/body/scopes", Code: "not-granted", Message: "must be permissions that you hold"}}}
	}
	return err
}

func (t *tokensOperations) page(r *http.Request, query store.TokenQuery, limit int) (api.ApiTokenPage, error) {
	scope := httpx.CursorScope(r)
	if cursor := r.URL.Query().Get("cursor"); cursor != "" {
		var from tokenCursor
		if err := t.cursor.Decode(scope, cursor, &from); err != nil {
			return api.ApiTokenPage{}, err
		}
		query.After = &from.ID
	}
	query.Limit, query.Now = limit+1, t.now().UTC()
	rows, err := t.db.ListTokens(r.Context(), query)
	if err != nil {
		return api.ApiTokenPage{}, tokensProblem(err)
	}
	out := api.ApiTokenPage{Items: make([]api.ApiToken, 0, min(limit, len(rows))), Page: api.PageInfo{Limit: limit}}
	if len(rows) > limit {
		next, err := t.cursor.Encode(scope, tokenCursor{ID: rows[limit-1].ID})
		if err != nil {
			return api.ApiTokenPage{}, err
		}
		out.Page.NextCursor = &next
		rows = rows[:limit]
	}
	for _, row := range rows {
		out.Items = append(out.Items, apiToken(row))
	}
	return out, nil
}

func (t *tokensOperations) listOwn(r *http.Request, params api.ListOwnTokensParams) (api.ApiTokenPage, error) {
	p, err := authPrincipal(r)
	if err != nil {
		return api.ApiTokenPage{}, err
	}
	limit, err := httpx.ParseLimit(r.URL.Query())
	if err != nil {
		return api.ApiTokenPage{}, err
	}
	return t.page(r, store.TokenQuery{UserID: &p.UserID, IncludeInactive: params.IncludeRevoked != nil && *params.IncludeRevoked}, limit)
}

func (t *tokensOperations) listAll(r *http.Request, params api.ListAllTokensParams) (api.ApiTokenPage, error) {
	limit, err := httpx.ParseLimit(r.URL.Query())
	if err != nil {
		return api.ApiTokenPage{}, err
	}
	return t.page(r, store.TokenQuery{UserID: params.UserId, IncludeInactive: params.IncludeRevoked != nil && *params.IncludeRevoked}, limit)
}

func (t *tokensOperations) createOwn(r *http.Request, body api.ApiTokenCreate) (api.ApiTokenCreated, error) {
	p, err := authPrincipal(r)
	if err != nil {
		return api.ApiTokenCreated{}, err
	}
	// The authoriser already refuses step-up operations to token principals;
	// a token never creates another token (SPEC-005, OQ-7).
	if p.IsToken {
		return api.ApiTokenCreated{}, &httpx.Problem{Code: httpx.CodeStepUpNotAvailable}
	}
	ctx := r.Context()
	held, err := t.permissions.EffectivePermissions(ctx, authz.Subject{Roles: p.Roles}, func(ctx context.Context) (bool, error) {
		return settings.Value[bool](ctx, t.settings, settings.AuthViewerExport)
	})
	if err != nil {
		return api.ApiTokenCreated{}, err
	}
	allowed := func(_ context.Context, _ uuid.UUID, scope string) (bool, error) {
		return slices.Contains(held, scope), nil
	}
	scopes := make([]string, 0, len(body.Scopes))
	for _, s := range body.Scopes {
		scopes = append(scopes, string(s))
	}
	var (
		row    store.Token
		secret string
	)
	err = t.db.InTx(ctx, func(q *store.Queries, tx pgx.Tx) error {
		service, err := token.New(q, allowed, t.now)
		if err != nil {
			return err
		}
		row, secret, err = service.Create(ctx, p.UserID, body.Name, scopes, body.ExpiresAt)
		if err != nil {
			return err
		}
		record, err := tokenEvent(r, row, "token.created", true)
		if err != nil {
			return err
		}
		return t.audit.WriteTx(ctx, tx, record)
	})
	if err != nil {
		return api.ApiTokenCreated{}, tokensProblem(err)
	}
	public := apiToken(row)
	return api.ApiTokenCreated{CreatedAt: public.CreatedAt, ExpiresAt: public.ExpiresAt, Id: public.Id, LastUsedAt: public.LastUsedAt,
		LastUsedIp: public.LastUsedIp, Name: public.Name, Prefix: public.Prefix, RevokedAt: public.RevokedAt, Scopes: public.Scopes,
		Token: &secret, UserId: public.UserId}, nil
}

// revoke revokes a token that owner (nil for any) holds. Revoking a revoked
// token answers success and records nothing new.
func (t *tokensOperations) revoke(r *http.Request, id openapi.UUID, owner *uuid.UUID) error {
	ctx := r.Context()
	err := t.db.InTx(ctx, func(q *store.Queries, tx pgx.Tx) error {
		// The lock makes a concurrent revoke wait and then see revoked_at, so
		// that only one of them writes token.revoked.
		row, err := q.LockToken(ctx, id)
		if err != nil {
			return err
		}
		if owner != nil && row.UserID != *owner {
			return store.ErrNotFound
		}
		if row.RevokedAt != nil {
			return nil
		}
		if err := q.RevokeToken(ctx, id, t.now().UTC()); err != nil {
			return err
		}
		record, err := tokenEvent(r, row, "token.revoked", false)
		if err != nil {
			return err
		}
		return t.audit.WriteTx(ctx, tx, record)
	})
	return tokensProblem(err)
}

func (t *tokensOperations) revokeOwn(r *http.Request, id openapi.UUID) error {
	p, err := authPrincipal(r)
	if err != nil {
		return err
	}
	return t.revoke(r, id, &p.UserID)
}

func (t *tokensOperations) revokeAny(r *http.Request, id openapi.UUID) error {
	return t.revoke(r, id, nil)
}
