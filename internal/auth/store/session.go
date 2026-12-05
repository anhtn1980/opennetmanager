package store

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	// TouchInterval is the least time between two writes of the last use of a
	// session or token (SPEC-001 §4.3).
	TouchInterval = time.Minute
	// SessionRetention is how long an expired session is kept (SPEC-001 §3.7).
	SessionRetention = 7 * 24 * time.Hour
	// MaxUserAgent is the length in characters to which a user agent is cut.
	MaxUserAgent = 400

	cleanupBatch = 5000
)

// Session is one server-side session. IDHash is the digest of the cookie value;
// SPEC-005 uses its bytes as the public id of the session.
type Session struct {
	IDHash     Digest
	UserID     uuid.UUID
	CreatedAt  time.Time
	LastSeenAt time.Time
	// ExpiresAt is the absolute end. Idle timeouts are the caller's rule.
	ExpiresAt time.Time
	// ClientIP is the zero value when unknown.
	ClientIP  netip.Addr
	UserAgent string
	MFAPassed bool
	StepUpAt  *time.Time
}

// NewSession describes a session to create. LastSeenAt starts at CreatedAt.
type NewSession struct {
	IDHash    Digest
	UserID    uuid.UUID
	CreatedAt time.Time
	ExpiresAt time.Time
	ClientIP  netip.Addr
	// UserAgent is untrusted; it is cleaned and cut to MaxUserAgent.
	UserAgent string
	MFAPassed bool
	StepUpAt  *time.Time
}

// SessionPosition is the place of a session in ListSessions.
type SessionPosition struct {
	CreatedAt time.Time
	IDHash    Digest
}

const sessionColumns = `s.id_hash, s.user_id, s.created_at, s.last_seen_at, s.expires_at,
	s.client_ip, s.user_agent, s.mfa_passed, s.step_up_at`

// selectSession reads the sessions of users that are not deleted.
const selectSession = `SELECT ` + sessionColumns + ` FROM onm.user_session s
	JOIN onm.app_user u ON u.id = s.user_id AND u.deleted_at IS NULL`

func scanSession(row pgx.CollectableRow) (Session, error) {
	var s Session
	var hash []byte
	var ip *netip.Addr
	var agent *string
	err := row.Scan(&hash, &s.UserID, &s.CreatedAt, &s.LastSeenAt, &s.ExpiresAt, &ip, &agent, &s.MFAPassed, &s.StepUpAt)
	if err != nil {
		return Session{}, err
	}
	if s.IDHash, err = DigestFromBytes(hash); err != nil {
		return Session{}, err
	}
	if ip != nil {
		s.ClientIP = *ip
	}
	if agent != nil {
		s.UserAgent = *agent
	}
	s.CreatedAt, s.LastSeenAt, s.ExpiresAt = s.CreatedAt.UTC(), s.LastSeenAt.UTC(), s.ExpiresAt.UTC()
	s.StepUpAt = utc(s.StepUpAt)
	return s, nil
}

// address returns the parameter for an inet column.
func address(a netip.Addr) *netip.Addr {
	if !a.IsValid() {
		return nil
	}
	// inet holds no zone.
	a = a.Unmap().WithZone("")
	return &a
}

// userAgent makes any header value storable.
func userAgent(s string) *string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, ""), "\x00", "")
	n := 0
	for i := range s {
		if n == MaxUserAgent {
			s = s[:i]
			break
		}
		n++
	}
	return optional(s)
}

// CreateSession stores a session of a user that is not deleted.
func (q *Queries) CreateSession(ctx context.Context, n NewSession) (Session, error) {
	if err := n.IDHash.check("id_hash"); err != nil {
		return Session{}, err
	}
	if n.CreatedAt.IsZero() || !n.ExpiresAt.After(n.CreatedAt) {
		return Session{}, &ValidationError{"expires_at", "must be later than created_at"}
	}
	var out Session
	err := q.atomic(ctx, func(q *Queries) error {
		if err := q.shareUser(ctx, n.UserID); err != nil {
			return err
		}
		var err error
		out, err = one(ctx, q, scanSession, `INSERT INTO onm.user_session AS s
			(id_hash, user_id, created_at, last_seen_at, expires_at, client_ip, user_agent, mfa_passed, step_up_at, updated_at)
			VALUES ($1, $2, $3::timestamptz, $3::timestamptz, $4, $5, $6, $7, $8, $3::timestamptz)
			RETURNING `+sessionColumns,
			n.IDHash[:], n.UserID, n.CreatedAt, n.ExpiresAt, address(n.ClientIP), userAgent(n.UserAgent), n.MFAPassed, n.StepUpAt)
		return err
	})
	if err != nil {
		return Session{}, err
	}
	return out, nil
}

// GetSession returns the session of the digest unless it has expired at now.
func (q *Queries) GetSession(ctx context.Context, id Digest, now time.Time) (Session, error) {
	if err := checkNow(now); err != nil {
		return Session{}, err
	}
	return one(ctx, q, scanSession, selectSession+` WHERE s.id_hash = $1 AND s.expires_at > $2`, id[:], now)
}

// ListSessions returns up to a page of the unexpired sessions of a user, oldest
// first, following after.
func (q *Queries) ListSessions(ctx context.Context, userID uuid.UUID, now time.Time, after *SessionPosition, limit int) ([]Session, error) {
	if err := checkNow(now); err != nil {
		return nil, err
	}
	sql, args := selectSession+` WHERE s.user_id = $1 AND s.expires_at > $2`, []any{userID, now}
	if after != nil {
		sql += ` AND (s.created_at, s.id_hash) > ($3, $4)`
		args = append(args, after.CreatedAt, after.IDHash[:])
	}
	args = append(args, pageLimit(limit))
	sql += fmt.Sprintf(` ORDER BY s.created_at, s.id_hash LIMIT $%d`, len(args))
	return list(ctx, q, scanSession, sql, args...)
}

// TouchSession notes the use of an unexpired session at now. It writes, and
// returns true, only if the last noted use is TouchInterval old.
func (q *Queries) TouchSession(ctx context.Context, id Digest, now time.Time) (bool, error) {
	if err := checkNow(now); err != nil {
		return false, err
	}
	n, err := q.exec(ctx, `UPDATE onm.user_session SET last_seen_at = $2::timestamptz, updated_at = $2::timestamptz
		WHERE id_hash = $1 AND expires_at > $2::timestamptz AND last_seen_at <= $3::timestamptz`,
		id[:], now, now.Add(-TouchInterval))
	return n == 1, err
}

// MarkStepUp notes a re-authentication in an unexpired session (SEC-011).
func (q *Queries) MarkStepUp(ctx context.Context, id Digest, now time.Time) error {
	if err := checkNow(now); err != nil {
		return err
	}
	return q.execOne(ctx, `UPDATE onm.user_session SET step_up_at = $2::timestamptz, updated_at = $2::timestamptz
		WHERE id_hash = $1 AND expires_at > $2::timestamptz`, id[:], now)
}

// RotateSession gives an unexpired session a new id and keeps everything else
// (SEC-004). Of two rotations of one id, one succeeds.
func (q *Queries) RotateSession(ctx context.Context, old, replacement Digest, now time.Time) error {
	if err := checkNow(now); err != nil {
		return err
	}
	if err := replacement.check("id_hash"); err != nil {
		return err
	}
	return q.execOne(ctx, `UPDATE onm.user_session SET id_hash = $2, updated_at = $3::timestamptz
		WHERE id_hash = $1 AND expires_at > $3::timestamptz`, old[:], replacement[:], now)
}

// RevokeSession ends one session of the user.
func (q *Queries) RevokeSession(ctx context.Context, userID uuid.UUID, id Digest) error {
	return q.execOne(ctx, `DELETE FROM onm.user_session WHERE user_id = $1 AND id_hash = $2`, userID, id[:])
}

// RevokeSessions ends all sessions of the user except those in keep and returns
// how many it ended.
func (q *Queries) RevokeSessions(ctx context.Context, userID uuid.UUID, keep ...Digest) (int64, error) {
	kept := make([][]byte, len(keep))
	for i := range keep {
		kept[i] = keep[i][:]
	}
	return q.exec(ctx, `DELETE FROM onm.user_session WHERE user_id = $1 AND NOT (id_hash = ANY($2::bytea[]))`, userID, kept)
}

// DeleteExpiredSessions deletes, in batches, the sessions that expired more than
// SessionRetention before now and returns how many. It may run on the
// maintenance pool.
func (q *Queries) DeleteExpiredSessions(ctx context.Context, now time.Time) (int64, error) {
	if err := checkNow(now); err != nil {
		return 0, err
	}
	var total int64
	for {
		n, err := q.exec(ctx, `DELETE FROM onm.user_session WHERE id_hash = ANY(ARRAY(
			SELECT id_hash FROM onm.user_session WHERE expires_at < $1 LIMIT $2))`, now.Add(-SessionRetention), cleanupBatch)
		total += n
		if err != nil || n < cleanupBatch {
			return total, err
		}
	}
}
