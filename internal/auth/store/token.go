package store

import (
	"context"
	"fmt"
	"net/netip"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// PrefixLength is the number of leading characters of a token that are stored
// for display.
const PrefixLength = 8

// Token is one API token. It carries no hash.
type Token struct {
	ID     uuid.UUID
	UserID uuid.UUID
	Name   string
	Prefix string
	Scopes []string
	// ExpiresAt is nil only for a row not written by this package; such a token
	// is unusable.
	ExpiresAt  *time.Time
	LastUsedAt *time.Time
	// LastUsedIP is the zero value when unknown.
	LastUsedIP netip.Addr
	RevokedAt  *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// NewToken describes a token to create. Its expiry is required (SEC-006); the
// limits on it and on the scopes are the caller's rules.
type NewToken struct {
	UserID uuid.UUID
	Name   string
	// Prefix is the first PrefixLength characters of the token.
	Prefix    string
	Hash      Digest
	Scopes    []string
	ExpiresAt time.Time
}

// TokenQuery selects a page of tokens, in the order of their creation.
type TokenQuery struct {
	// UserID restricts the list to one owner.
	UserID *uuid.UUID
	// IncludeInactive keeps revoked tokens and those expired at Now.
	IncludeInactive bool
	Now             time.Time
	// After is the id of the last token of the previous page.
	After *uuid.UUID
	Limit int
}

const tokenColumns = `t.id, t.user_id, t.name, t.prefix, t.scopes, t.expires_at, t.last_used_at, t.last_used_ip,
	t.revoked_at, t.created_at, t.updated_at`

// selectToken reads the tokens of users that are not deleted.
const selectToken = `SELECT ` + tokenColumns + ` FROM onm.api_token t
	JOIN onm.app_user u ON u.id = t.user_id AND u.deleted_at IS NULL`

func scanToken(row pgx.CollectableRow) (Token, error) {
	var t Token
	var ip *netip.Addr
	err := row.Scan(&t.ID, &t.UserID, &t.Name, &t.Prefix, &t.Scopes, &t.ExpiresAt, &t.LastUsedAt, &ip,
		&t.RevokedAt, &t.CreatedAt, &t.UpdatedAt)
	if ip != nil {
		t.LastUsedIP = *ip
	}
	t.ExpiresAt, t.LastUsedAt, t.RevokedAt = utc(t.ExpiresAt), utc(t.LastUsedAt), utc(t.RevokedAt)
	t.CreatedAt, t.UpdatedAt = t.CreatedAt.UTC(), t.UpdatedAt.UTC()
	return t, err
}

// CreateToken stores a token of a user that is not deleted.
func (q *Queries) CreateToken(ctx context.Context, n NewToken) (Token, error) {
	if err := n.Hash.check("token_hash"); err != nil {
		return Token{}, err
	}
	switch {
	case n.Name == "":
		return Token{}, &ValidationError{"name", "is missing"}
	case utf8.RuneCountInString(n.Prefix) != PrefixLength:
		return Token{}, &ValidationError{"prefix", "must be 8 characters"}
	case n.ExpiresAt.IsZero():
		return Token{}, &ValidationError{"expires_at", "is missing"}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Token{}, fmt.Errorf("auth store: new id: %w", err)
	}
	if n.Scopes == nil {
		n.Scopes = []string{}
	}
	var out Token
	err = q.atomic(ctx, func(q *Queries) error {
		if err := q.shareUser(ctx, n.UserID); err != nil {
			return err
		}
		var err error
		out, err = one(ctx, q, scanToken, `INSERT INTO onm.api_token AS t
			(id, user_id, name, prefix, token_hash, scopes, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+tokenColumns,
			id, n.UserID, n.Name, n.Prefix, n.Hash[:], n.Scopes, n.ExpiresAt)
		return err
	})
	if err != nil {
		return Token{}, err
	}
	return out, nil
}

// LookupToken returns the token of the digest if it is usable at now: not
// revoked, not expired and of a user that is not deleted. The status of the user
// is the caller's to check.
func (q *Queries) LookupToken(ctx context.Context, hash Digest, now time.Time) (Token, error) {
	if err := checkNow(now); err != nil {
		return Token{}, err
	}
	return one(ctx, q, scanToken, selectToken+` WHERE t.token_hash = $1 AND t.revoked_at IS NULL AND t.expires_at > $2`,
		hash[:], now)
}

// GetToken returns a token, usable or not.
func (q *Queries) GetToken(ctx context.Context, id uuid.UUID) (Token, error) {
	return one(ctx, q, scanToken, selectToken+` WHERE t.id = $1`, id)
}

// LockToken is GetToken that also locks the token's row until the transaction
// ends, so that two transactions that read and then change it take turns.
func (q *Queries) LockToken(ctx context.Context, id uuid.UUID) (Token, error) {
	return one(ctx, q, scanToken, selectToken+` WHERE t.id = $1 FOR UPDATE OF t`, id)
}

// ListTokens returns up to a page of tokens.
func (q *Queries) ListTokens(ctx context.Context, p TokenQuery) ([]Token, error) {
	sql, args := selectToken+` WHERE true`, []any{}
	arg := func(v any) int { args = append(args, v); return len(args) }
	if p.UserID != nil {
		sql += fmt.Sprintf(" AND t.user_id = $%d", arg(*p.UserID))
	}
	if !p.IncludeInactive {
		if err := checkNow(p.Now); err != nil {
			return nil, err
		}
		sql += fmt.Sprintf(" AND t.revoked_at IS NULL AND t.expires_at > $%d", arg(p.Now))
	}
	if p.After != nil {
		// Ids are UUID version 7 and so follow the order of creation.
		sql += fmt.Sprintf(" AND t.id > $%d", arg(*p.After))
	}
	sql += fmt.Sprintf(" ORDER BY t.id LIMIT $%d", arg(pageLimit(p.Limit)))
	return list(ctx, q, scanToken, sql, args...)
}

// MarkTokenUsed notes the use of an unrevoked, unexpired token. It writes, and
// returns true, only if the last noted use is TouchInterval old.
func (q *Queries) MarkTokenUsed(ctx context.Context, id uuid.UUID, now time.Time, from netip.Addr) (bool, error) {
	if err := checkNow(now); err != nil {
		return false, err
	}
	n, err := q.exec(ctx, `UPDATE onm.api_token SET last_used_at = $2::timestamptz, last_used_ip = $3,
		updated_at = $2::timestamptz
		WHERE id = $1 AND revoked_at IS NULL AND expires_at > $2::timestamptz
		  AND (last_used_at IS NULL OR last_used_at <= $4::timestamptz)`,
		id, now, address(from), now.Add(-TouchInterval))
	return n == 1, err
}

const revoke = `UPDATE onm.api_token SET revoked_at = coalesce(revoked_at, $2::timestamptz),
	updated_at = CASE WHEN revoked_at IS NULL THEN $2::timestamptz ELSE updated_at END`

// RevokeToken revokes a token of any user. Revoking it again changes nothing.
func (q *Queries) RevokeToken(ctx context.Context, id uuid.UUID, now time.Time) error {
	return q.execOne(ctx, revoke+` WHERE id = $1`, id, now)
}

// RevokeUserToken is RevokeToken restricted to the tokens of one user.
func (q *Queries) RevokeUserToken(ctx context.Context, userID, id uuid.UUID, now time.Time) error {
	return q.execOne(ctx, revoke+` WHERE id = $1 AND user_id = $3`, id, now, userID)
}

// RevokeTokens revokes every unrevoked token of the user and returns how many.
func (q *Queries) RevokeTokens(ctx context.Context, userID uuid.UUID, now time.Time) (int64, error) {
	return q.exec(ctx, revoke+` WHERE user_id = $1 AND revoked_at IS NULL`, userID, now)
}
