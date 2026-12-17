package store

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// RoleAdmin is the key of the administrator role.
const RoleAdmin = "admin"

// Role is a seeded role. Its permissions are informational: the catalogue lives
// in code (SPEC-001 §4.3).
type Role struct {
	Key         string
	Description string
	Permissions []string
}

// RoleAssignment gives a user a role in one site, or in all sites when SiteID is
// nil.
type RoleAssignment struct {
	Role   string
	SiteID *uuid.UUID
}

// ListRoles returns the roles ordered by key.
func (q *Queries) ListRoles(ctx context.Context) ([]Role, error) {
	return list(ctx, q, pgx.RowToStructByPos[Role],
		`SELECT key, description, permissions FROM onm.role ORDER BY key`)
}

// loadRoles fills in the role assignments of the users.
func (q *Queries) loadRoles(ctx context.Context, users []User) error {
	if len(users) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(users))
	at := make(map[uuid.UUID]int, len(users))
	for i, u := range users {
		ids[i], at[u.ID] = u.ID, i
		users[i].Roles = []RoleAssignment{}
	}
	type row struct {
		UserID uuid.UUID
		Role   string
		SiteID *uuid.UUID
	}
	rows, err := list(ctx, q, pgx.RowToStructByPos[row], `SELECT user_id, role_key, site_id FROM onm.user_role
		WHERE user_id = ANY($1) ORDER BY role_key, site_id NULLS FIRST`, ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		u := &users[at[r.UserID]]
		u.Roles = append(u.Roles, RoleAssignment{r.Role, r.SiteID})
	}
	return nil
}

func (q *Queries) insertRoles(ctx context.Context, userID uuid.UUID, roles []RoleAssignment) error {
	for _, r := range roles {
		// The foreign key accepts a deleted site; this does not. The lock holds
		// off its deletion until the assignment is committed.
		if r.SiteID != nil {
			_, err := one(ctx, q, pgx.RowTo[uuid.UUID], `SELECT id FROM onm.site
				WHERE id = $1 AND deleted_at IS NULL FOR SHARE`, *r.SiteID)
			if errors.Is(err, ErrNotFound) {
				return ErrUnknownSite
			}
			if err != nil {
				return err
			}
		}
		if _, err := q.exec(ctx, `INSERT INTO onm.user_role (user_id, role_key, site_id) VALUES ($1, $2, $3)`,
			userID, r.Role, r.SiteID); err != nil {
			return err
		}
	}
	return nil
}

// ReplaceRoles makes roles the only assignments of the user. It does not end or
// rotate sessions; the caller does (SEC-004). A change that may remove an
// administrator is guarded with CountActiveAdmins.
func (q *Queries) ReplaceRoles(ctx context.Context, userID uuid.UUID, roles []RoleAssignment, conditions ...Precondition) (User, error) {
	return q.change(ctx, userID, conditions, func(q *Queries) error {
		if _, err := q.exec(ctx, `DELETE FROM onm.user_role WHERE user_id = $1`, userID); err != nil {
			return err
		}
		if err := q.insertRoles(ctx, userID, roles); err != nil {
			return err
		}
		return q.execOne(ctx, `UPDATE onm.app_user SET `+nextVersion+` WHERE id = $1`, userID)
	})
}

// adminChanges serialises the changes that may leave no administrator.
const adminChanges = `SELECT pg_advisory_xact_lock(hashtextextended('onm.user_role/admin', 0))`

// CountActiveAdmins returns the number of active users with the global
// administrator role (an assignment with no site, the only one that grants
// user.manage), and makes other transactions that call it wait until this
// one ends. Call it inside InTx: after the change that may remove an
// administrator, return an error if the result is 0 (SPEC-005 last-admin), and
// call it once before that change as well, so that the lock comes first.
func (q *Queries) CountActiveAdmins(ctx context.Context) (int, error) {
	if _, err := q.exec(ctx, adminChanges); err != nil {
		return 0, err
	}
	return one(ctx, q, pgx.RowTo[int], `SELECT count(*)::int FROM onm.app_user u
		WHERE u.deleted_at IS NULL AND u.status = 'active'
		  AND EXISTS (SELECT 1 FROM onm.user_role r WHERE r.user_id = u.id AND r.role_key = $1 AND r.site_id IS NULL)`, RoleAdmin)
}

// SiteInUse reports whether a user that is not deleted has a role in the site.
// The inventory store calls it in the transaction that deletes a site.
func SiteInUse(ctx context.Context, tx pgx.Tx, siteID uuid.UUID) (bool, error) {
	return one(ctx, On(tx), pgx.RowTo[bool], `SELECT EXISTS (SELECT 1 FROM onm.user_role r
		JOIN onm.app_user u ON u.id = r.user_id WHERE r.site_id = $1 AND u.deleted_at IS NULL)`, siteID)
}
