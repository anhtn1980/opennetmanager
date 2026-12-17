package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Status is the state of a user.
type Status string

// The states of a user.
const (
	StatusActive   Status = "active"
	StatusLocked   Status = "locked"
	StatusDisabled Status = "disabled"
)

// User is one user that is not deleted. It carries no password hash.
type User struct {
	ID          uuid.UUID
	Username    string
	DisplayName string
	Email       *string
	Status      Status
	Locale      string
	// MFAEnrolled reports whether a second factor is stored (M3).
	MFAEnrolled       bool
	LastLoginAt       *time.Time
	PasswordChangedAt *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
	// Roles are ordered by role key and site, assignments to all sites first.
	Roles []RoleAssignment
}

// Version is the row version for entity tags (SPEC-005 D12). It grows with every
// change of the user or of its roles, but not with login bookkeeping.
func (u User) Version() int64 { return u.UpdatedAt.UnixMicro() }

// Credentials is what the authentication services need to check a login. Do not
// pass it further.
type Credentials struct {
	User User
	// PasswordHash is empty for a user without a local password.
	PasswordHash PasswordHash
	// FailedLogins counts the failures since the last success.
	FailedLogins int
}

// NewUser describes a user to create.
type NewUser struct {
	Username    string
	DisplayName string
	Email       *string
	// PasswordHash may be empty for a user without a local password. Otherwise
	// password_changed_at is set to the time of creation.
	PasswordHash PasswordHash
	// Status defaults to active and Locale to en.
	Status Status
	Locale string
	Roles  []RoleAssignment
}

// UserChanges is a partial update: nil fields keep their value.
type UserChanges struct {
	DisplayName *string
	// SetEmail makes Email, which may be nil, the new address.
	SetEmail bool
	Email    *string
	Status   *Status
	Locale   *string
}

// Precondition inspects the current user, under a lock of its row, and stops a
// write by returning an error, which the write returns unchanged.
type Precondition func(current User) error

// UserSort is a sort key of ListUsers; a leading "-" sorts descending. The empty
// value sorts by username. Equal keys are ordered by id.
type UserSort string

// The sort keys of the API. A user who never logged in sorts before all others
// by last_login_at.
const (
	SortUsername    UserSort = "username"
	SortDisplayName UserSort = "display_name"
	SortLastLoginAt UserSort = "last_login_at"
	SortCreatedAt   UserSort = "created_at"
)

// UserQuery selects a page of users.
type UserQuery struct {
	// Search keeps the users whose username, display name or address contains
	// it, ignoring case.
	Search string
	Status Status
	Role   string
	Sort   UserSort
	// After is the id of the last user of the previous page of the same listing.
	After *uuid.UUID
	Limit int
}

const userColumns = `t.id, t.username::text, t.display_name, t.email::text, t.status, t.locale,
	t.mfa_vault_entry_id IS NOT NULL, t.last_login_at, t.password_changed_at, t.created_at, t.updated_at`

const selectUser = `SELECT ` + userColumns + ` FROM onm.app_user t WHERE t.deleted_at IS NULL`

// nextVersion keeps updated_at strictly increasing, even if the clock steps
// back, because it is the row version.
const nextVersion = `updated_at = greatest(clock_timestamp(), updated_at + interval '1 microsecond')`

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func userFields(u *User) []any {
	return []any{&u.ID, &u.Username, &u.DisplayName, &u.Email, &u.Status, &u.Locale,
		&u.MFAEnrolled, &u.LastLoginAt, &u.PasswordChangedAt, &u.CreatedAt, &u.UpdatedAt}
}

func (u *User) normalise() {
	u.LastLoginAt, u.PasswordChangedAt = utc(u.LastLoginAt), utc(u.PasswordChangedAt)
	u.CreatedAt, u.UpdatedAt = u.CreatedAt.UTC(), u.UpdatedAt.UTC()
}

func scanUser(row pgx.CollectableRow) (User, error) {
	var u User
	err := row.Scan(userFields(&u)...)
	u.normalise()
	return u, err
}

func scanCredentials(row pgx.CollectableRow) (Credentials, error) {
	var c Credentials
	var hash *string
	err := row.Scan(append(userFields(&c.User), &hash, &c.FailedLogins)...)
	c.User.normalise()
	if hash != nil {
		c.PasswordHash = PasswordHash(*hash)
	}
	return c, err
}

// optional turns the empty string into NULL.
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func email(address *string) *string {
	if address == nil {
		return nil
	}
	return optional(*address)
}

// CreateUser stores a new user with its role assignments.
func (q *Queries) CreateUser(ctx context.Context, n NewUser) (User, error) {
	if n.Username == "" {
		return User{}, &ValidationError{"username", "is missing"}
	}
	if n.PasswordHash != "" {
		if err := n.PasswordHash.check(); err != nil {
			return User{}, err
		}
	}
	if n.Status == "" {
		n.Status = StatusActive
	}
	if n.Locale == "" {
		n.Locale = "en"
	}
	id, err := uuid.NewV7()
	if err != nil {
		return User{}, fmt.Errorf("auth store: new id: %w", err)
	}
	var out User
	err = q.atomic(ctx, func(q *Queries) error {
		_, err := q.exec(ctx, `INSERT INTO onm.app_user
			(id, username, display_name, email, password_hash, status, locale, password_changed_at)
			VALUES ($1, $2, $3, $4, $5::text, $6, $7, CASE WHEN $5::text IS NOT NULL THEN now() END)`,
			id, n.Username, n.DisplayName, email(n.Email), optional(string(n.PasswordHash)), string(n.Status), n.Locale)
		if err != nil {
			return err
		}
		if err := q.insertRoles(ctx, id, n.Roles); err != nil {
			return err
		}
		out, err = q.GetUser(ctx, id)
		return err
	})
	if err != nil {
		return User{}, err
	}
	return out, nil
}

func (q *Queries) withRoles(ctx context.Context, u User, err error) (User, error) {
	if err != nil {
		return User{}, err
	}
	users := []User{u}
	if err := q.loadRoles(ctx, users); err != nil {
		return User{}, err
	}
	return users[0], nil
}

// GetUser returns a user.
func (q *Queries) GetUser(ctx context.Context, id uuid.UUID) (User, error) {
	u, err := one(ctx, q, scanUser, selectUser+` AND t.id = $1`, id)
	return q.withRoles(ctx, u, err)
}

// GetUserByUsername returns the user of the name, ignoring case.
func (q *Queries) GetUserByUsername(ctx context.Context, username string) (User, error) {
	u, err := one(ctx, q, scanUser, selectUser+` AND t.username = $1::text::public.citext`, username)
	return q.withRoles(ctx, u, err)
}

const selectCredentials = `SELECT ` + userColumns + `, t.password_hash, t.failed_logins
	FROM onm.app_user t WHERE t.deleted_at IS NULL`

func (q *Queries) credentials(ctx context.Context, where string, arg any) (Credentials, error) {
	c, err := one(ctx, q, scanCredentials, selectCredentials+where, arg)
	if err != nil {
		return Credentials{}, err
	}
	c.User, err = q.withRoles(ctx, c.User, nil)
	if err != nil {
		return Credentials{}, err
	}
	return c, nil
}

// CredentialsByUsername returns what a login with the name, ignoring case, is
// checked against.
func (q *Queries) CredentialsByUsername(ctx context.Context, username string) (Credentials, error) {
	return q.credentials(ctx, ` AND t.username = $1::text::public.citext`, username)
}

// CredentialsByID is CredentialsByUsername for a known user.
func (q *Queries) CredentialsByID(ctx context.Context, id uuid.UUID) (Credentials, error) {
	return q.credentials(ctx, ` AND t.id = $1`, id)
}

// HasUsers reports whether any user was ever created, deleted ones included.
func (q *Queries) HasUsers(ctx context.Context) (bool, error) {
	return one(ctx, q, pgx.RowTo[bool], `SELECT EXISTS (SELECT 1 FROM onm.app_user)`)
}

// ListUsers returns up to a page of users.
func (q *Queries) ListUsers(ctx context.Context, p UserQuery) ([]User, error) {
	if p.Sort == "" {
		p.Sort = SortUsername
	}
	key, descending := strings.CutPrefix(string(p.Sort), "-")
	// The expression becomes part of the statement: only known keys may pass.
	column, ok := map[UserSort]string{
		SortUsername:    "%s.username",
		SortDisplayName: "%s.display_name",
		SortLastLoginAt: "coalesce(%s.last_login_at, '-infinity'::timestamptz)",
		SortCreatedAt:   "%s.created_at",
	}[UserSort(key)]
	if !ok {
		return nil, &ValidationError{"sort", "is not a sort key of this list"}
	}
	direction, follows := "ASC", ">"
	if descending {
		direction, follows = "DESC", "<"
	}
	sql, args := selectUser, []any{}
	arg := func(v any) int { args = append(args, v); return len(args) }
	if p.Search != "" {
		n := arg(p.Search)
		sql += fmt.Sprintf(` AND (strpos(lower(t.username::text), lower($%[1]d)) > 0
			OR strpos(lower(t.display_name), lower($%[1]d)) > 0
			OR strpos(lower(coalesce(t.email::text, '')), lower($%[1]d)) > 0)`, n)
	}
	if p.Status != "" {
		sql += fmt.Sprintf(" AND t.status = $%d", arg(string(p.Status)))
	}
	if p.Role != "" {
		sql += fmt.Sprintf(" AND EXISTS (SELECT 1 FROM onm.user_role r WHERE r.user_id = t.id AND r.role_key = $%d)", arg(p.Role))
	}
	byKey := fmt.Sprintf(column, "t")
	if p.After != nil {
		// The position is read from the row, deleted or not.
		sql += fmt.Sprintf(" AND (%s, t.id) %s (SELECT %s, a.id FROM onm.app_user a WHERE a.id = $%d)",
			byKey, follows, fmt.Sprintf(column, "a"), arg(*p.After))
	}
	sql += fmt.Sprintf(" ORDER BY %s %s, t.id %s LIMIT $%d", byKey, direction, direction, arg(pageLimit(p.Limit)))
	users, err := list(ctx, q, scanUser, sql, args...)
	if err != nil {
		return nil, err
	}
	if err := q.loadRoles(ctx, users); err != nil {
		return nil, err
	}
	return users, nil
}

// lockUser locks the row of a user and checks the preconditions against it.
func (q *Queries) lockUser(ctx context.Context, id uuid.UUID, conditions []Precondition) (User, error) {
	u, err := one(ctx, q, scanUser, selectUser+` AND t.id = $1 FOR NO KEY UPDATE`, id)
	u, err = q.withRoles(ctx, u, err)
	if err != nil {
		return User{}, err
	}
	for _, condition := range conditions {
		if err := condition(u); err != nil {
			return User{}, err
		}
	}
	return u, nil
}

// change runs write on a locked user and returns the user afterwards.
func (q *Queries) change(ctx context.Context, id uuid.UUID, conditions []Precondition, write func(*Queries) error) (User, error) {
	var out User
	err := q.atomic(ctx, func(q *Queries) error {
		if _, err := q.lockUser(ctx, id, conditions); err != nil {
			return err
		}
		if err := write(q); err != nil {
			return err
		}
		var err error
		out, err = q.GetUser(ctx, id)
		return err
	})
	if err != nil {
		return User{}, err
	}
	return out, nil
}

// UpdateUser changes a user. Setting the status to active, which unlocks a
// locked account (SPEC-005), also clears the count of failed logins, even if the
// user was active already; the time of the last login stays. It does not end
// sessions; the caller does where the change calls for it.
func (q *Queries) UpdateUser(ctx context.Context, id uuid.UUID, c UserChanges, conditions ...Precondition) (User, error) {
	var status *string
	if c.Status != nil {
		s := string(*c.Status)
		status = &s
	}
	return q.change(ctx, id, conditions, func(q *Queries) error {
		return q.execOne(ctx, `UPDATE onm.app_user SET display_name = coalesce($2, display_name),
			email = CASE WHEN $3 THEN $4::text::public.citext ELSE email END,
			status = coalesce($5::text, status), locale = coalesce($6, locale),
			failed_logins = CASE WHEN $5::text = 'active' THEN 0 ELSE failed_logins END, `+nextVersion+`
			WHERE id = $1`, id, c.DisplayName, c.SetEmail, email(c.Email), status, c.Locale)
	})
}

// SetPassword stores a new password hash and the time of the change. It does not
// end sessions; the caller does (SEC-004).
func (q *Queries) SetPassword(ctx context.Context, id uuid.UUID, h PasswordHash, conditions ...Precondition) (User, error) {
	if err := h.check(); err != nil {
		return User{}, err
	}
	return q.change(ctx, id, conditions, func(q *Queries) error {
		return q.execOne(ctx, `UPDATE onm.app_user SET password_hash = $2, password_changed_at = clock_timestamp(), `+
			nextVersion+` WHERE id = $1`, id, string(h))
	})
}

// RehashPassword replaces the hash old of the same password by one with other
// parameters. It changes nothing and returns false if the stored hash is no
// longer old, so that it cannot undo a password change made meanwhile.
func (q *Queries) RehashPassword(ctx context.Context, id uuid.UUID, old, replacement PasswordHash) (bool, error) {
	if err := replacement.check(); err != nil {
		return false, err
	}
	n, err := q.exec(ctx, `UPDATE onm.app_user SET password_hash = $3
		WHERE id = $1 AND password_hash = $2 AND deleted_at IS NULL`, id, string(old), string(replacement))
	return n == 1, err
}

// RecordLoginFailure counts a failed login and returns the count since the last
// success. The count stops at the largest value of its column.
func (q *Queries) RecordLoginFailure(ctx context.Context, id uuid.UUID) (int, error) {
	return one(ctx, q, pgx.RowTo[int], `UPDATE onm.app_user SET failed_logins = least(failed_logins + 1, 32767)
		WHERE id = $1 AND deleted_at IS NULL RETURNING failed_logins`, id)
}

// RecordLoginSuccess clears the count of failures and notes the time of the
// login.
func (q *Queries) RecordLoginSuccess(ctx context.Context, id uuid.UUID, at time.Time) error {
	return q.execOne(ctx, `UPDATE onm.app_user SET failed_logins = 0, last_login_at = $2
		WHERE id = $1 AND deleted_at IS NULL`, id, at)
}

// DeleteUser hides a user, ends its sessions and revokes its API tokens. The
// username and address become free; role assignments stay with the row.
func (q *Queries) DeleteUser(ctx context.Context, id uuid.UUID, conditions ...Precondition) error {
	return q.atomic(ctx, func(q *Queries) error {
		if _, err := q.lockUser(ctx, id, conditions); err != nil {
			return err
		}
		if err := q.execOne(ctx, `UPDATE onm.app_user SET deleted_at = clock_timestamp(), `+nextVersion+
			` WHERE id = $1`, id); err != nil {
			return err
		}
		if _, err := q.exec(ctx, `DELETE FROM onm.user_session WHERE user_id = $1`, id); err != nil {
			return err
		}
		_, err := q.exec(ctx, `UPDATE onm.api_token SET revoked_at = clock_timestamp(), updated_at = clock_timestamp()
			WHERE user_id = $1 AND revoked_at IS NULL`, id)
		return err
	})
}

// shareUser holds off the deletion of an active user until the transaction ends.
// It returns ErrNotFound for a deleted one.
func (q *Queries) shareUser(ctx context.Context, id uuid.UUID) error {
	_, err := one(ctx, q, pgx.RowTo[uuid.UUID], `SELECT id FROM onm.app_user
		WHERE id = $1 AND deleted_at IS NULL FOR SHARE`, id)
	return err
}

// CompleteLogin serializes session issuance with password and status changes.
// The callback may only use q for database work so that issuance and login
// bookkeeping roll back together. Password verification runs before this call.
func (s *Store) CompleteLogin(ctx context.Context, id uuid.UUID, verified PasswordHash, at time.Time, issue func(q *Queries) error) error {
	return s.WithVerifiedUser(ctx, id, verified, func(q *Queries, _ pgx.Tx) error {
		if err := q.RecordLoginSuccess(ctx, id, at); err != nil {
			return err
		}
		return issue(q)
	})
}

// WithVerifiedUser locks the active account and rechecks a previously verified
// password hash before applying a credential-dependent mutation. The callback
// uses the supplied transaction for all writes, including audit.
func (s *Store) WithVerifiedUser(ctx context.Context, id uuid.UUID, verified PasswordHash, change func(*Queries, pgx.Tx) error) error {
	return s.InTx(ctx, func(q *Queries, tx pgx.Tx) error {
		user, err := q.lockUser(ctx, id, nil)
		if err != nil {
			return err
		}
		if user.Status != StatusActive || verified == "" {
			return ErrNotFound
		}
		current, err := q.CredentialsByID(ctx, id)
		if err != nil {
			return err
		}
		if current.PasswordHash != verified {
			return ErrNotFound
		}
		return change(q, tx)
	})
}
