//go:build integration

package store_test

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/auth/password"
	"github.com/anhtn1980/opennetmanager/internal/auth/store"
	"github.com/anhtn1980/opennetmanager/internal/platform/db"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrate"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrations"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
)

// The seeded ids of migration 0002.
var siteOne = uuid.MustParse("00000000-0000-7000-8000-000000000001")

const fakeHash store.PasswordHash = "$argon2id$v=19$m=65536,t=3,p=1$c2FsdHNhbHQ$aGFzaGhhc2g"

func start(t *testing.T) (context.Context, *testdb.DB, *store.Store) {
	t.Helper()
	d := testdb.New(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	return ctx, d, store.New(d.App)
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantErr(t *testing.T, what string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("%s: error = %v, want %v", what, err, want)
	}
}

func wantInvalid(t *testing.T, field string, err error) {
	t.Helper()
	var invalid *store.ValidationError
	if !errors.As(err, &invalid) || invalid.Field != field {
		t.Errorf("error = %v, want a validation error of %s", err, field)
	}
}

func ptr[T any](v T) *T { return &v }

func addUser(t *testing.T, ctx context.Context, s *store.Store, name string, roles ...string) store.User {
	t.Helper()
	n := store.NewUser{Username: name, DisplayName: name, PasswordHash: fakeHash}
	for _, r := range roles {
		n.Roles = append(n.Roles, store.RoleAssignment{Role: r})
	}
	return must[store.User](t)(s.CreateUser(ctx, n))
}

func count(t *testing.T, ctx context.Context, p *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	ok(t, p.QueryRow(ctx, sql, args...).Scan(&n))
	return n
}

func names(users []store.User) string {
	var out []string
	for _, u := range users {
		out = append(out, u.Username)
	}
	return strings.Join(out, " ")
}

func TestUsers(t *testing.T) {
	ctx, _, s := start(t)
	user := must[store.User](t)

	if has := must[bool](t)(s.HasUsers(ctx)); has {
		t.Error("a new database has users")
	}
	alice := user(s.CreateUser(ctx, store.NewUser{
		Username: "Alice", DisplayName: "Alice A", Email: ptr("Alice@example.net"), PasswordHash: fakeHash,
		Roles: []store.RoleAssignment{{Role: "operator", SiteID: &siteOne}, {Role: "operator"}},
	}))
	if alice.ID.Version() != 7 || alice.Status != store.StatusActive || alice.Locale != "en" || alice.MFAEnrolled ||
		alice.PasswordChangedAt == nil || alice.LastLoginAt != nil {
		t.Errorf("created = %+v", alice)
	}
	if len(alice.Roles) != 2 || alice.Roles[0].SiteID != nil || *alice.Roles[1].SiteID != siteOne {
		t.Errorf("roles = %+v", alice.Roles)
	}

	// Usernames and addresses ignore case.
	_, err := s.CreateUser(ctx, store.NewUser{Username: "aLICE", DisplayName: "x"})
	wantErr(t, "same username", err, store.ErrUsernameTaken)
	_, err = s.CreateUser(ctx, store.NewUser{Username: "other", DisplayName: "x", Email: ptr("alice@EXAMPLE.net")})
	wantErr(t, "same address", err, store.ErrEmailTaken)
	if got := user(s.GetUserByUsername(ctx, "ALICE")); got.ID != alice.ID || got.Username != "Alice" {
		t.Errorf("by name = %+v", got)
	}
	c := must[store.Credentials](t)(s.CredentialsByUsername(ctx, "alice"))
	if c.User.ID != alice.ID || c.PasswordHash != fakeHash || c.FailedLogins != 0 || len(c.User.Roles) != 2 {
		t.Errorf("credentials of %s", c.User.Username)
	}
	_, err = s.CredentialsByUsername(ctx, "nobody")
	wantErr(t, "unknown user", err, store.ErrNotFound)

	// A user without a local password.
	bob := user(s.CreateUser(ctx, store.NewUser{Username: "bob", DisplayName: "Bob", Email: ptr(""), Locale: "vi"}))
	if bob.Email != nil || bob.PasswordChangedAt != nil || bob.Roles == nil || len(bob.Roles) != 0 {
		t.Errorf("created = %+v", bob)
	}
	if c := must[store.Credentials](t)(s.CredentialsByID(ctx, bob.ID)); c.PasswordHash != "" {
		t.Error("bob has a password hash")
	}

	_, err = s.CreateUser(ctx, store.NewUser{DisplayName: "x"})
	wantInvalid(t, "username", err)
	_, err = s.CreateUser(ctx, store.NewUser{Username: "p", DisplayName: "x", PasswordHash: "a plain password"})
	wantInvalid(t, "password_hash", err)
	_, err = s.CreateUser(ctx, store.NewUser{Username: "p", DisplayName: "x", Status: "gone"})
	wantInvalid(t, "status", err)
	_, err = s.CreateUser(ctx, store.NewUser{Username: "p", DisplayName: "x", Locale: "fr"})
	wantInvalid(t, "locale", err)
	// A refused role assignment leaves no user behind.
	_, err = s.CreateUser(ctx, store.NewUser{Username: "p", DisplayName: "x", Roles: []store.RoleAssignment{{Role: "root"}}})
	wantErr(t, "unknown role", err, store.ErrUnknownRole)
	_, err = s.GetUserByUsername(ctx, "p")
	wantErr(t, "no half user", err, store.ErrNotFound)

	// Login bookkeeping leaves the version alone.
	for want := 1; want <= 3; want++ {
		if got := must[int](t)(s.RecordLoginFailure(ctx, alice.ID)); got != want {
			t.Errorf("failures = %d, want %d", got, want)
		}
	}
	at := time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)
	ok(t, s.RecordLoginSuccess(ctx, alice.ID, at))
	c = must[store.Credentials](t)(s.CredentialsByID(ctx, alice.ID))
	if c.FailedLogins != 0 || !c.User.LastLoginAt.Equal(at) || c.User.Version() != alice.Version() {
		t.Errorf("after success: failures %d, user %+v", c.FailedLogins, c.User)
	}

	updated := user(s.UpdateUser(ctx, alice.ID, store.UserChanges{
		DisplayName: ptr("Alice B"), Status: ptr(store.StatusDisabled), Locale: ptr("vi"),
	}))
	if updated.DisplayName != "Alice B" || updated.Status != store.StatusDisabled || updated.Locale != "vi" ||
		*updated.Email != "Alice@example.net" || updated.Version() <= alice.Version() {
		t.Errorf("updated = %+v", updated)
	}
	if got := user(s.UpdateUser(ctx, alice.ID, store.UserChanges{SetEmail: true})); got.Email != nil {
		t.Errorf("address kept: %v", *got.Email)
	}
	stale := errors.New("stale")
	unchanged := func(u store.User) error {
		if u.Version() != alice.Version() {
			return stale
		}
		return nil
	}
	_, err = s.UpdateUser(ctx, alice.ID, store.UserChanges{DisplayName: ptr("lost")}, unchanged)
	wantErr(t, "stale update", err, stale)
	wantErr(t, "stale delete", s.DeleteUser(ctx, alice.ID, unchanged), stale)

	const newer store.PasswordHash = "$argon2id$v=19$m=65536,t=3,p=1$bmV3c2FsdA$bmV3aGFzaA"
	before := user(s.GetUser(ctx, alice.ID))
	after := user(s.SetPassword(ctx, alice.ID, newer))
	if !after.PasswordChangedAt.After(*alice.PasswordChangedAt) || after.Version() <= before.Version() {
		t.Errorf("after set password = %+v", after)
	}
	// A rehash of the replaced password changes nothing.
	if done := must[bool](t)(s.RehashPassword(ctx, alice.ID, fakeHash, fakeHash+"x")); done {
		t.Error("an outdated rehash was stored")
	}
	if done := must[bool](t)(s.RehashPassword(ctx, alice.ID, newer, newer+"x")); !done {
		t.Error("rehash not stored")
	}
	c = must[store.Credentials](t)(s.CredentialsByID(ctx, alice.ID))
	if c.PasswordHash != newer+"x" || c.User.Version() != after.Version() ||
		!c.User.PasswordChangedAt.Equal(*after.PasswordChangedAt) {
		t.Errorf("after rehash = %+v", c.User)
	}
	_, err = s.SetPassword(ctx, alice.ID, "")
	wantInvalid(t, "password_hash", err)

	unknown := uuid.New()
	_, err = s.GetUser(ctx, unknown)
	wantErr(t, "get unknown", err, store.ErrNotFound)
	_, err = s.UpdateUser(ctx, unknown, store.UserChanges{})
	wantErr(t, "update unknown", err, store.ErrNotFound)
	_, err = s.RecordLoginFailure(ctx, unknown)
	wantErr(t, "failure of unknown", err, store.ErrNotFound)
	wantErr(t, "delete unknown", s.DeleteUser(ctx, unknown), store.ErrNotFound)
}

func TestListUsers(t *testing.T) {
	ctx, _, s := start(t)
	carol := addUser(t, ctx, s, "carol", "admin")
	addUser(t, ctx, s, "Alice", "viewer")
	bob := addUser(t, ctx, s, "bob", "viewer", "operator")
	dave := addUser(t, ctx, s, "dave")
	must[store.User](t)(s.UpdateUser(ctx, dave.ID, store.UserChanges{
		Status: ptr(store.StatusDisabled), SetEmail: true, Email: ptr("zed@example.net"),
	}))
	ok(t, s.RecordLoginSuccess(ctx, bob.ID, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)))
	ok(t, s.RecordLoginSuccess(ctx, carol.ID, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)))

	list := func(q store.UserQuery) []store.User {
		t.Helper()
		return must[[]store.User](t)(s.ListUsers(ctx, q))
	}
	for _, c := range []struct {
		query store.UserQuery
		want  string
	}{
		{store.UserQuery{}, "Alice bob carol dave"},
		{store.UserQuery{Sort: "-username"}, "dave carol bob Alice"},
		{store.UserQuery{Sort: "created_at"}, "carol Alice bob dave"},
		{store.UserQuery{Search: "AL"}, "Alice"},
		{store.UserQuery{Search: "zed@"}, "dave"},
		{store.UserQuery{Search: "%"}, ""},
		{store.UserQuery{Status: store.StatusDisabled}, "dave"},
		{store.UserQuery{Role: "viewer"}, "Alice bob"},
		{store.UserQuery{Role: "viewer", Search: "bo", Status: store.StatusActive}, "bob"},
	} {
		if got := names(list(c.query)); got != c.want {
			t.Errorf("%+v: %q, want %q", c.query, got, c.want)
		}
	}
	if got := list(store.UserQuery{Role: "operator"}); len(got) != 1 || len(got[0].Roles) != 2 {
		t.Errorf("roles of the list = %+v", got)
	}
	// Pages of one visit every user once, whatever the key.
	for _, sort := range []store.UserSort{"username", "-username", "display_name", "-display_name",
		"last_login_at", "-last_login_at", "created_at", "-created_at"} {
		all := names(list(store.UserQuery{Sort: sort}))
		var paged []store.User
		var after *uuid.UUID
		for range 6 {
			page := list(store.UserQuery{Sort: sort, Limit: 1, After: after})
			if len(page) == 0 {
				break
			}
			paged, after = append(paged, page...), &page[0].ID
		}
		if got := names(paged); got != all || len(paged) != 4 {
			t.Errorf("%s: pages %q, list %q", sort, got, all)
		}
	}
	// Those who never logged in come first.
	if got := names(list(store.UserQuery{Sort: "last_login_at"})); !strings.HasSuffix(got, "bob carol") {
		t.Errorf("by last login = %q", got)
	}
	_, err := s.ListUsers(ctx, store.UserQuery{Sort: "password_hash"})
	wantInvalid(t, "sort", err)
}

// Setting a user active unlocks it (SPEC-005) without counting as a login.
func TestUnlockClearsFailedLogins(t *testing.T) {
	ctx, _, s := start(t)
	u := addUser(t, ctx, s, "nina")
	for range 3 {
		must[int](t)(s.RecordLoginFailure(ctx, u.ID))
	}
	failures := func(want int) store.User {
		t.Helper()
		c := must[store.Credentials](t)(s.CredentialsByID(ctx, u.ID))
		if c.FailedLogins != want || c.User.LastLoginAt != nil {
			t.Errorf("failures = %d, want %d; last login %v", c.FailedLogins, want, c.User.LastLoginAt)
		}
		return c.User
	}
	update := func(c store.UserChanges, conditions ...store.Precondition) error {
		_, err := s.UpdateUser(ctx, u.ID, c, conditions...)
		return err
	}
	ok(t, update(store.UserChanges{Status: ptr(store.StatusLocked)}))
	ok(t, update(store.UserChanges{DisplayName: ptr("Nina")}))
	ok(t, update(store.UserChanges{Status: ptr(store.StatusDisabled)}))
	failures(3)
	stale := errors.New("stale")
	wantErr(t, "refused unlock", update(store.UserChanges{Status: ptr(store.StatusActive)},
		func(store.User) error { return stale }), stale)
	before := failures(3)
	ok(t, update(store.UserChanges{Status: ptr(store.StatusActive)}))
	if after := failures(0); after.Status != store.StatusActive || after.Version() <= before.Version() {
		t.Errorf("unlocked = %+v", after)
	}
	// Also for a user that is active but has failures.
	must[int](t)(s.RecordLoginFailure(ctx, u.ID))
	ok(t, update(store.UserChanges{Status: ptr(store.StatusActive)}))
	failures(0)
}

// An expired session or token does not come back for a time that was never set.
func TestZeroTimeDoesNotReviveExpired(t *testing.T) {
	ctx, _, s := start(t)
	u := addUser(t, ctx, s, "oscar")
	past := time.Now().Add(-time.Hour)
	session := must[store.Session](t)(s.CreateSession(ctx, store.NewSession{
		IDHash: store.Hash("old"), UserID: u.ID, CreatedAt: past.Add(-time.Hour), ExpiresAt: past,
	}))
	token := must[store.Token](t)(s.CreateToken(ctx, store.NewToken{
		UserID: u.ID, Name: "old", Prefix: "onm_iiii", Hash: store.Hash("old-token"), ExpiresAt: past,
	}))
	_, err := s.GetSession(ctx, session.IDHash, time.Time{})
	wantInvalid(t, "now", err)
	_, err = s.LookupToken(ctx, store.Hash("old-token"), time.Time{})
	wantInvalid(t, "now", err)
	_, err = s.ListSessions(ctx, u.ID, time.Time{}, nil, 0)
	wantInvalid(t, "now", err)
	_, err = s.ListTokens(ctx, store.TokenQuery{})
	wantInvalid(t, "now", err)
	wantInvalid(t, "now", s.MarkStepUp(ctx, session.IDHash, time.Time{}))
	wantInvalid(t, "now", s.RotateSession(ctx, session.IDHash, store.Hash("new"), time.Time{}))
	_, err = s.MarkTokenUsed(ctx, token.ID, time.Time{}, netip.Addr{})
	wantInvalid(t, "now", err)
	// A list that includes the inactive needs no time.
	if got := must[[]store.Token](t)(s.ListTokens(ctx, store.TokenQuery{IncludeInactive: true})); len(got) != 1 || got[0].LastUsedAt != nil {
		t.Errorf("tokens = %+v", got)
	}
}

// SPEC-001 AC-4 and card: partial uniques after soft delete.
func TestDeleteUserFreesNamesAndEndsAccess(t *testing.T) {
	ctx, d, s := start(t)
	now := time.Now()
	u := must[store.User](t)(s.CreateUser(ctx, store.NewUser{
		Username: "erin", DisplayName: "Erin", Email: ptr("erin@example.net"), PasswordHash: fakeHash,
	}))
	session := store.NewSession{IDHash: store.Hash("s1"), UserID: u.ID, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	must[store.Session](t)(s.CreateSession(ctx, session))
	token := store.NewToken{UserID: u.ID, Name: "ci", Prefix: "onm_aaaa", Hash: store.Hash("t1"), ExpiresAt: now.Add(time.Hour)}
	created := must[store.Token](t)(s.CreateToken(ctx, token))

	ok(t, s.DeleteUser(ctx, u.ID))
	_, err := s.GetUser(ctx, u.ID)
	wantErr(t, "get deleted", err, store.ErrNotFound)
	_, err = s.CredentialsByUsername(ctx, "erin")
	wantErr(t, "credentials of deleted", err, store.ErrNotFound)
	wantErr(t, "delete twice", s.DeleteUser(ctx, u.ID), store.ErrNotFound)
	_, err = s.GetSession(ctx, session.IDHash, now)
	wantErr(t, "session of deleted", err, store.ErrNotFound)
	_, err = s.LookupToken(ctx, token.Hash, now)
	wantErr(t, "token of deleted", err, store.ErrNotFound)
	_, err = s.GetToken(ctx, created.ID)
	wantErr(t, "get token of deleted", err, store.ErrNotFound)
	if n := count(t, ctx, d.Admin, "SELECT count(*) FROM onm.user_session"); n != 0 {
		t.Errorf("%d sessions left", n)
	}
	if n := count(t, ctx, d.Admin, "SELECT count(*) FROM onm.api_token WHERE revoked_at IS NULL"); n != 0 {
		t.Errorf("%d unrevoked tokens left", n)
	}
	session.IDHash = store.Hash("s2")
	_, err = s.CreateSession(ctx, session)
	wantErr(t, "session for deleted", err, store.ErrNotFound)
	token.Hash, token.Prefix = store.Hash("t2"), "onm_bbbb"
	_, err = s.CreateToken(ctx, token)
	wantErr(t, "token for deleted", err, store.ErrNotFound)

	again := must[store.User](t)(s.CreateUser(ctx, store.NewUser{Username: "ERIN", DisplayName: "E", Email: ptr("Erin@example.net")}))
	token.UserID = again.ID
	must[store.Token](t)(s.CreateToken(ctx, token))
	if has := must[bool](t)(s.HasUsers(ctx)); !has {
		t.Error("no users")
	}
}

// Card: cascade of sessions on user delete. The store itself only deletes
// softly; the cascade is a property of the schema.
func TestHardDeleteCascades(t *testing.T) {
	ctx, d, s := start(t)
	now := time.Now()
	u, other := addUser(t, ctx, s, "frank", "viewer"), addUser(t, ctx, s, "grace", "viewer")
	for i, id := range []uuid.UUID{u.ID, u.ID, other.ID} {
		must[store.Session](t)(s.CreateSession(ctx, store.NewSession{
			IDHash: store.Hash(fmt.Sprint(i)), UserID: id, CreatedAt: now, ExpiresAt: now.Add(time.Hour),
		}))
	}
	_, err := d.App.Exec(ctx, "DELETE FROM onm.app_user WHERE id = $1", u.ID)
	ok(t, err)
	if n := count(t, ctx, d.Admin, "SELECT count(*) FROM onm.user_session"); n != 1 {
		t.Errorf("%d sessions left, want that of the other user", n)
	}
	if n := count(t, ctx, d.Admin, "SELECT count(*) FROM onm.user_role"); n != 1 {
		t.Errorf("%d assignments left", n)
	}
	// Tokens and external identities are not pure child rows.
	must[store.Token](t)(s.CreateToken(ctx, store.NewToken{
		UserID: other.ID, Name: "n", Prefix: "onm_cccc", Hash: store.Hash("t"), ExpiresAt: now.Add(time.Hour),
	}))
	refused(t, ctx, d.App, "23503", "DELETE FROM onm.app_user WHERE id = $1", other.ID)
	// setting.updated_by now refers to app_user.
	refused(t, ctx, d.App, "23503", "INSERT INTO onm.setting (key, value, updated_by) VALUES ('k', '1', $1)", u.ID)
	_, err = d.App.Exec(ctx, "INSERT INTO onm.setting (key, value, updated_by) VALUES ('k', '1', $1)", other.ID)
	ok(t, err)
	// auth_identity is unique per provider and subject.
	insert := "INSERT INTO onm.auth_identity (id, user_id, provider, subject) VALUES (onm.uuid_v7(), $1, 'oidc', 'abc')"
	_, err = d.App.Exec(ctx, insert, other.ID)
	ok(t, err)
	refused(t, ctx, d.App, "23505", insert, other.ID)
}

func refused(t *testing.T, ctx context.Context, p *pgxpool.Pool, code, sql string, args ...any) {
	t.Helper()
	_, err := p.Exec(ctx, sql, args...)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != code {
		t.Errorf("%s: error = %v, want SQLSTATE %s", sql, err, code)
	}
}

// The matrix of SPEC-005 §3.3. Equality with x-onm-permission-catalogue of the
// OpenAPI document is tested by CARD-M1-28.
func TestRoleSeed(t *testing.T) {
	ctx, d, s := start(t)
	viewer := []string{"self", "stream.subscribe", "site.read", "job.read", "inventory.read", "endpoints.read",
		"topology.read", "history.read", "identity.read"}
	operator := append(slices.Clone(viewer), "export", "settings.read", "job.cancel", "discovery.read",
		"discovery.run", "inventory.edit", "endpoints.edit", "identity.review")
	admin := append(slices.Clone(operator), "site.manage", "user.manage", "token.manage", "settings.manage",
		"audit.read", "discovery.manage", "credential.read", "credential.manage", "inventory.delete", "identity.admin")
	want := map[string][]string{"viewer": viewer, "operator": operator, "admin": admin}

	check := func() {
		t.Helper()
		roles := must[[]store.Role](t)(s.ListRoles(ctx))
		if len(roles) != 3 {
			t.Fatalf("%d roles", len(roles))
		}
		for _, r := range roles {
			got, expected := slices.Sorted(slices.Values(r.Permissions)), slices.Sorted(slices.Values(want[r.Key]))
			if !slices.Equal(got, expected) || r.Description == "" {
				t.Errorf("%s: %v, want %v", r.Key, got, expected)
			}
		}
	}
	check()

	// Applying the seed again changes nothing, also after an edit.
	data, err := migrations.FS.ReadFile("0003_auth_init.sql")
	ok(t, err)
	_, seed, found := strings.Cut(string(data), "INSERT INTO onm.role")
	seed, _, closed := strings.Cut(seed, "ON CONFLICT DO NOTHING;")
	if !found || !closed {
		t.Fatal("seed statement not found in the migration")
	}
	seed = "INSERT INTO onm.role" + seed + "ON CONFLICT DO NOTHING"
	_, err = d.Owner.Exec(ctx, "UPDATE onm.role SET description = 'edited' WHERE key = 'viewer'")
	ok(t, err)
	tag, err := d.Owner.Exec(ctx, seed)
	ok(t, err)
	if tag.RowsAffected() != 0 {
		t.Errorf("re-applying the seed wrote %d rows", tag.RowsAffected())
	}
	if n := count(t, ctx, d.Admin, "SELECT count(*) FROM onm.role WHERE description = 'edited'"); n != 1 {
		t.Error("re-applying the seed overwrote a row")
	}
	check()
}

func TestRoleAssignments(t *testing.T) {
	ctx, d, s := start(t)
	u := addUser(t, ctx, s, "heidi", "viewer")
	inUse := func() (used bool) {
		t.Helper()
		ok(t, s.InTx(ctx, func(_ *store.Queries, tx pgx.Tx) (err error) {
			used, err = store.SiteInUse(ctx, tx, siteOne)
			return err
		}))
		return used
	}
	if inUse() {
		t.Error("site in use before any assignment to it")
	}
	changed := must[store.User](t)(s.ReplaceRoles(ctx, u.ID, []store.RoleAssignment{{Role: "admin", SiteID: &siteOne}}))
	if len(changed.Roles) != 1 || changed.Roles[0].Role != "admin" || changed.Version() <= u.Version() {
		t.Errorf("replaced = %+v", changed)
	}
	if !inUse() {
		t.Error("site not in use")
	}

	for what, c := range map[string]struct {
		roles []store.RoleAssignment
		want  error
	}{
		"unknown role": {[]store.RoleAssignment{{Role: "viewer"}, {Role: "root"}}, store.ErrUnknownRole},
		"unknown site": {[]store.RoleAssignment{{Role: "viewer", SiteID: ptr(uuid.New())}}, store.ErrUnknownSite},
	} {
		_, err := s.ReplaceRoles(ctx, u.ID, c.roles)
		wantErr(t, what, err, c.want)
	}
	_, err := s.ReplaceRoles(ctx, u.ID, []store.RoleAssignment{{Role: "viewer"}, {Role: "viewer"}})
	wantInvalid(t, "roles", err)
	_, err = d.Owner.Exec(ctx, `INSERT INTO onm.site (id, slug, name, deleted_at)
		VALUES ('00000000-0000-7000-8000-0000000000aa', 'gone', 'Gone', now())`)
	ok(t, err)
	gone := uuid.MustParse("00000000-0000-7000-8000-0000000000aa")
	_, err = s.ReplaceRoles(ctx, u.ID, []store.RoleAssignment{{Role: "viewer", SiteID: &gone}})
	wantErr(t, "deleted site", err, store.ErrUnknownSite)
	if got := must[store.User](t)(s.GetUser(ctx, u.ID)); len(got.Roles) != 1 || got.Roles[0].Role != "admin" {
		t.Errorf("refused changes were kept: %+v", got.Roles)
	}
	ok(t, s.DeleteUser(ctx, u.ID))
	if inUse() {
		t.Error("a deleted user keeps the site in use")
	}
}

// Two administrators who remove each other at once leave one of them.
func TestLastAdminGuard(t *testing.T) {
	ctx, _, s := start(t)
	admins := []store.User{addUser(t, ctx, s, "root1", "admin"), addUser(t, ctx, s, "root2", "admin")}
	last := errors.New("last administrator")
	errs := make([]error, len(admins))
	var wg sync.WaitGroup
	for i, a := range admins {
		wg.Go(func() {
			errs[i] = s.InTx(ctx, func(q *store.Queries, _ pgx.Tx) error {
				if _, err := q.CountActiveAdmins(ctx); err != nil {
					return err
				}
				if _, err := q.ReplaceRoles(ctx, a.ID, nil); err != nil {
					return err
				}
				n, err := q.CountActiveAdmins(ctx)
				if err == nil && n == 0 {
					err = last
				}
				return err
			})
		})
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Errorf("errors = %v", errs)
	}
	if n := must[int](t)(s.CountActiveAdmins(ctx)); n != 1 {
		t.Errorf("%d administrators left", n)
	}
	// An administrator of one site does not manage users, so it does not count.
	scoped := addUser(t, ctx, s, "siteadmin")
	must[store.User](t)(s.ReplaceRoles(ctx, scoped.ID, []store.RoleAssignment{{Role: "admin", SiteID: &siteOne}}))
	if n := must[int](t)(s.CountActiveAdmins(ctx)); n != 1 {
		t.Errorf("%d administrators counted with a site administrator", n)
	}
}

func TestSessions(t *testing.T) {
	ctx, d, s := start(t)
	session := must[store.Session](t)
	u, other := addUser(t, ctx, s, "ivan"), addUser(t, ctx, s, "judy")
	t0 := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	create := func(name string, owner uuid.UUID, at time.Time) store.Session {
		t.Helper()
		return session(s.CreateSession(ctx, store.NewSession{
			IDHash: store.Hash(name), UserID: owner, CreatedAt: at, ExpiresAt: at.Add(12 * time.Hour),
			ClientIP: netip.MustParseAddr("192.0.2.10"), UserAgent: strings.Repeat("x", 500),
		}))
	}
	a := create("a", u.ID, t0)
	if !a.CreatedAt.Equal(t0) || !a.LastSeenAt.Equal(t0) || a.ClientIP.String() != "192.0.2.10" ||
		len(a.UserAgent) != store.MaxUserAgent || a.MFAPassed || a.StepUpAt != nil {
		t.Errorf("created = %+v", a)
	}
	bare := session(s.CreateSession(ctx, store.NewSession{
		IDHash: store.Hash("bare"), UserID: u.ID, CreatedAt: t0.Add(time.Second), ExpiresAt: t0.Add(time.Hour), MFAPassed: true,
	}))
	if bare.ClientIP.IsValid() || bare.UserAgent != "" || !bare.MFAPassed {
		t.Errorf("created = %+v", bare)
	}
	_, err := s.CreateSession(ctx, store.NewSession{IDHash: a.IDHash, UserID: u.ID, CreatedAt: t0, ExpiresAt: t0.Add(time.Hour)})
	wantErr(t, "same id", err, store.ErrDigestTaken)
	_, err = s.CreateSession(ctx, store.NewSession{UserID: u.ID, CreatedAt: t0, ExpiresAt: t0.Add(time.Hour)})
	wantInvalid(t, "id_hash", err)
	_, err = s.CreateSession(ctx, store.NewSession{IDHash: store.Hash("x"), UserID: u.ID, CreatedAt: t0, ExpiresAt: t0})
	wantInvalid(t, "expires_at", err)

	// Expiry is judged by the time passed in.
	_, err = s.GetSession(ctx, a.IDHash, t0.Add(12*time.Hour))
	wantErr(t, "expired", err, store.ErrNotFound)

	// At most one write per minute.
	touch := func(at time.Duration, want bool) {
		t.Helper()
		if got := must[bool](t)(s.TouchSession(ctx, a.IDHash, t0.Add(at))); got != want {
			t.Errorf("touch at +%s wrote %t", at, got)
		}
	}
	touch(30*time.Second, false)
	touch(time.Minute, true)
	touch(time.Minute+59*time.Second, false)
	touch(2*time.Minute, true)
	touch(13*time.Hour, false)
	if got := session(s.GetSession(ctx, a.IDHash, t0)); !got.LastSeenAt.Equal(t0.Add(2 * time.Minute)) {
		t.Errorf("last seen = %s", got.LastSeenAt)
	}

	ok(t, s.MarkStepUp(ctx, a.IDHash, t0.Add(3*time.Minute)))
	wantErr(t, "step-up of expired", s.MarkStepUp(ctx, a.IDHash, t0.Add(13*time.Hour)), store.ErrNotFound)

	rotated := store.Hash("a2")
	wantErr(t, "rotate onto another", s.RotateSession(ctx, a.IDHash, bare.IDHash, t0), store.ErrDigestTaken)
	ok(t, s.RotateSession(ctx, a.IDHash, rotated, t0))
	wantErr(t, "rotate twice", s.RotateSession(ctx, a.IDHash, store.Hash("a3"), t0), store.ErrNotFound)
	_, err = s.GetSession(ctx, a.IDHash, t0)
	wantErr(t, "old id", err, store.ErrNotFound)
	got := session(s.GetSession(ctx, rotated, t0))
	if !got.CreatedAt.Equal(t0) || !got.StepUpAt.Equal(t0.Add(3*time.Minute)) {
		t.Errorf("rotated = %+v", got)
	}

	c := create("c", u.ID, t0.Add(2*time.Second))
	foreign := create("foreign", other.ID, t0)
	list := func(after *store.SessionPosition, limit int) []store.Session {
		t.Helper()
		return must[[]store.Session](t)(s.ListSessions(ctx, u.ID, t0, after, limit))
	}
	all := list(nil, 0)
	if len(all) != 3 || all[0].IDHash != rotated || all[1].IDHash != bare.IDHash || all[2].IDHash != c.IDHash {
		t.Fatalf("list of %d sessions in the wrong order", len(all))
	}
	rest := list(&store.SessionPosition{CreatedAt: all[0].CreatedAt, IDHash: all[0].IDHash}, 1)
	if len(rest) != 1 || rest[0].IDHash != bare.IDHash {
		t.Errorf("second page of %d", len(rest))
	}
	if n := len(must[[]store.Session](t)(s.ListSessions(ctx, u.ID, t0.Add(2*time.Hour), nil, 0))); n != 2 {
		t.Errorf("%d sessions unexpired after two hours", n)
	}

	wantErr(t, "revoke another user's", s.RevokeSession(ctx, u.ID, foreign.IDHash), store.ErrNotFound)
	ok(t, s.RevokeSession(ctx, u.ID, bare.IDHash))
	wantErr(t, "revoke twice", s.RevokeSession(ctx, u.ID, bare.IDHash), store.ErrNotFound)
	if n := must[int64](t)(s.RevokeSessions(ctx, u.ID, rotated)); n != 1 {
		t.Errorf("revoked %d, want 1", n)
	}
	create("d", u.ID, t0)
	if n := must[int64](t)(s.RevokeSessions(ctx, u.ID)); n != 2 {
		t.Errorf("revoked %d, want 2", n)
	}
	session(s.GetSession(ctx, foreign.IDHash, t0))

	// Cleanup keeps expired sessions for seven days and runs as onm_maint.
	old := create("old", u.ID, t0.Add(-30*24*time.Hour))
	create("recent", u.ID, t0.Add(-3*24*time.Hour))
	_, err = d.Owner.Exec(ctx, `INSERT INTO onm.user_session (id_hash, user_id, last_seen_at, expires_at)
		SELECT sha256(convert_to('bulk' || i, 'UTF8')), $1, $2, $2 FROM generate_series(1, 5001) i`, u.ID, old.ExpiresAt)
	ok(t, err)
	maint := store.New(d.Maint)
	if n := must[int64](t)(maint.DeleteExpiredSessions(ctx, t0)); n != 5002 {
		t.Errorf("cleanup deleted %d, want 5002", n)
	}
	if n := count(t, ctx, d.Admin, "SELECT count(*) FROM onm.user_session"); n != 2 {
		t.Errorf("%d sessions left, want the recent and the foreign one", n)
	}
}

func TestTokens(t *testing.T) {
	ctx, d, s := start(t)
	token := must[store.Token](t)
	u, other := addUser(t, ctx, s, "kate"), addUser(t, ctx, s, "liam")
	t0 := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	n := store.NewToken{UserID: u.ID, Name: "ci", Prefix: "onm_dddd", Hash: store.Hash("one"),
		Scopes: []string{"inventory.read"}, ExpiresAt: t0.Add(24 * time.Hour)}
	a := token(s.CreateToken(ctx, n))
	if a.ID.Version() != 7 || a.Prefix != n.Prefix || !slices.Equal(a.Scopes, n.Scopes) || !a.ExpiresAt.Equal(n.ExpiresAt) ||
		a.LastUsedAt != nil || a.LastUsedIP.IsValid() || a.RevokedAt != nil {
		t.Errorf("created = %+v", a)
	}

	dup := n
	dup.Prefix, dup.Hash = "onm_eeee", store.Hash("two")
	_, err := s.CreateToken(ctx, dup)
	wantErr(t, "same name", err, store.ErrTokenNameTaken)
	dup.Name, dup.Prefix = "other", n.Prefix
	_, err = s.CreateToken(ctx, dup)
	wantErr(t, "same prefix", err, store.ErrPrefixTaken)
	dup.Prefix, dup.Hash = "onm_eeee", n.Hash
	_, err = s.CreateToken(ctx, dup)
	wantErr(t, "same token", err, store.ErrDigestTaken)
	for field, bad := range map[string]func(*store.NewToken){
		"token_hash": func(x *store.NewToken) { x.Hash = store.Digest{} },
		"name":       func(x *store.NewToken) { x.Name = "" },
		"prefix":     func(x *store.NewToken) { x.Prefix = "onm_a_whole_token" },
		"expires_at": func(x *store.NewToken) { x.ExpiresAt = time.Time{} },
	} {
		x := dup
		x.Hash = store.Hash("three")
		bad(&x)
		_, err = s.CreateToken(ctx, x)
		wantInvalid(t, field, err)
	}

	if got := token(s.LookupToken(ctx, n.Hash, t0)); got.ID != a.ID {
		t.Errorf("looked up = %+v", got)
	}
	_, err = s.LookupToken(ctx, store.Hash("unknown"), t0)
	wantErr(t, "unknown token", err, store.ErrNotFound)
	_, err = s.LookupToken(ctx, n.Hash, n.ExpiresAt)
	wantErr(t, "expired token", err, store.ErrNotFound)

	// At most one write per minute, time and address together.
	use := func(at time.Duration, from string, want bool) {
		t.Helper()
		if got := must[bool](t)(s.MarkTokenUsed(ctx, a.ID, t0.Add(at), netip.MustParseAddr(from))); got != want {
			t.Errorf("use at +%s wrote %t", at, got)
		}
	}
	use(0, "192.0.2.1", true)
	use(59*time.Second, "192.0.2.2", false)
	if got := token(s.GetToken(ctx, a.ID)); !got.LastUsedAt.Equal(t0) || got.LastUsedIP.String() != "192.0.2.1" {
		t.Errorf("used = %+v", got)
	}
	use(time.Minute, "2001:db8::2", true)
	use(48*time.Hour, "192.0.2.3", false)
	if got := token(s.GetToken(ctx, a.ID)); got.LastUsedIP.String() != "2001:db8::2" {
		t.Errorf("used from %s", got.LastUsedIP)
	}

	b := token(s.CreateToken(ctx, store.NewToken{UserID: u.ID, Name: "short", Prefix: "onm_ffff",
		Hash: store.Hash("b"), ExpiresAt: t0.Add(time.Hour)}))
	c := token(s.CreateToken(ctx, store.NewToken{UserID: other.ID, Name: "ci", Prefix: "onm_gggg",
		Hash: store.Hash("c"), ExpiresAt: t0.Add(24 * time.Hour)}))
	ids := func(q store.TokenQuery) []uuid.UUID {
		t.Helper()
		var out []uuid.UUID
		for _, x := range must[[]store.Token](t)(s.ListTokens(ctx, q)) {
			out = append(out, x.ID)
		}
		return out
	}
	expect := func(what string, got []uuid.UUID, want ...uuid.UUID) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", what, got, want)
		}
	}
	expect("all", ids(store.TokenQuery{Now: t0}), a.ID, b.ID, c.ID)
	expect("page", ids(store.TokenQuery{Now: t0, After: &a.ID, Limit: 1}), b.ID)
	expect("one user, later", ids(store.TokenQuery{Now: t0.Add(2 * time.Hour), UserID: &u.ID}), a.ID)

	wantErr(t, "revoke another user's", s.RevokeUserToken(ctx, u.ID, c.ID, t0), store.ErrNotFound)
	ok(t, s.RevokeUserToken(ctx, u.ID, a.ID, t0))
	ok(t, s.RevokeToken(ctx, a.ID, t0.Add(time.Hour)))
	if got := token(s.GetToken(ctx, a.ID)); !got.RevokedAt.Equal(t0) {
		t.Errorf("revoked at %s, want the first time", got.RevokedAt)
	}
	wantErr(t, "revoke unknown", s.RevokeToken(ctx, uuid.New(), t0), store.ErrNotFound)
	// LockToken makes a second reader wait for the first transaction and then
	// see its change: two revokes take turns (PR #143 review).
	locked, release := make(chan struct{}), make(chan struct{})
	first := make(chan error, 1)
	go func() {
		first <- s.InTx(ctx, func(q *store.Queries, _ pgx.Tx) error {
			if _, err := q.LockToken(ctx, c.ID); err != nil {
				return err
			}
			close(locked)
			<-release
			return q.RevokeToken(ctx, c.ID, t0)
		})
	}()
	<-locked
	second := make(chan store.Token, 1)
	go func() {
		_ = s.InTx(ctx, func(q *store.Queries, _ pgx.Tx) error {
			row, err := q.LockToken(ctx, c.ID)
			second <- row
			return err
		})
	}()
	waited := true
	var got store.Token
	select {
	case got = <-second:
		waited = false
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	ok(t, <-first)
	if waited {
		got = <-second
	}
	if !waited || got.RevokedAt == nil {
		t.Errorf("second LockToken: waited %v, revoked_at %v", waited, got.RevokedAt)
	}
	c.RevokedAt = nil
	_, err = d.Owner.Exec(ctx, `UPDATE onm.api_token SET revoked_at = NULL WHERE id = $1`, c.ID)
	ok(t, err)
	_, err = s.LookupToken(ctx, n.Hash, t0)
	wantErr(t, "revoked token", err, store.ErrNotFound)
	if wrote := must[bool](t)(s.MarkTokenUsed(ctx, a.ID, t0.Add(time.Hour), netip.Addr{})); wrote {
		t.Error("a revoked token was marked used")
	}
	// The name of a revoked token is free.
	n.Prefix, n.Hash = "onm_hhhh", store.Hash("again")
	again := token(s.CreateToken(ctx, n))
	if got := must[int64](t)(s.RevokeTokens(ctx, u.ID, t0)); got != 2 {
		t.Errorf("revoked %d, want 2", got)
	}
	expect("active", ids(store.TokenQuery{Now: t0}), c.ID)
	expect("with revoked", ids(store.TokenQuery{Now: t0, IncludeInactive: true, UserID: &u.ID}), a.ID, b.ID, again.ID)
}

// recorder keeps every statement and argument that reaches the driver.
type recorder struct {
	mu  sync.Mutex
	log strings.Builder
}

func (r *recorder) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.log.WriteString(d.SQL + "\n")
	for _, a := range d.Args {
		switch v := a.(type) {
		case []byte:
			fmt.Fprintf(&r.log, "%s %x\n", v, v)
		case *string:
			if v != nil {
				r.log.WriteString(*v + "\n")
			}
		default:
			fmt.Fprintf(&r.log, "%v\n", v)
		}
	}
	return ctx
}

func (r *recorder) TraceQueryEnd(_ context.Context, _ *pgx.Conn, d pgx.TraceQueryEndData) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d.Err != nil {
		r.log.WriteString(d.Err.Error() + "\n")
	}
}

// SEC-002, SEC-004, SEC-006: neither a column nor a statement or error of the
// store holds a password, session id or token.
func TestNoPlaintextSecretIsStored(t *testing.T) {
	ctx, d, _ := start(t)
	trace := &recorder{}
	app, err := db.NewAppPool(ctx, d.AppDSN, func(c *pgxpool.Config) { c.MaxConns, c.ConnConfig.Tracer = 2, trace })
	ok(t, err)
	t.Cleanup(app.Close)
	s := store.New(app)

	const (
		pass   = "canary-password-Zq7xW2"
		cookie = "canary-cookie-Hh3kP9"
		secret = "onm_canary-token-Vb5nM1"
	)
	hasher := must[*password.Hasher](t)(password.NewHasher(password.Params{MemoryKiB: password.MinMemoryKiB, Iterations: 2, Parallelism: 1}))
	hashed := store.PasswordHash(hasher.Hash(pass))
	u := must[store.User](t)(s.CreateUser(ctx, store.NewUser{Username: "mallory", DisplayName: "M", PasswordHash: hashed}))
	now := time.Now()
	ns := store.NewSession{IDHash: store.Hash(cookie), UserID: u.ID, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	must[store.Session](t)(s.CreateSession(ctx, ns))
	nt := store.NewToken{UserID: u.ID, Name: "ci", Prefix: secret[:store.PrefixLength], Hash: store.Hash(secret), ExpiresAt: now.Add(time.Hour)}
	must[store.Token](t)(s.CreateToken(ctx, nt))
	must[store.Session](t)(s.GetSession(ctx, ns.IDHash, now))
	must[store.Token](t)(s.LookupToken(ctx, nt.Hash, now))
	if c := must[store.Credentials](t)(s.CredentialsByUsername(ctx, "mallory")); hasher.Verify(pass, string(c.PasswordHash)) != nil {
		t.Error("the stored hash does not verify")
	}

	// Errors of refused writes quote neither secrets nor hashes.
	var failures []string
	_, err = s.CreateSession(ctx, ns)
	failures = append(failures, fmt.Sprintf("%+v", err))
	nt.Name, nt.Prefix = "second", "onm_zzzz"
	_, err = s.CreateToken(ctx, nt)
	failures = append(failures, fmt.Sprintf("%+v", err))
	_, err = s.CreateUser(ctx, store.NewUser{Username: "MALLORY", DisplayName: "M", PasswordHash: hashed})
	failures = append(failures, fmt.Sprintf("%+v", err))
	text := strings.Join(failures, "\n")
	for _, h := range []string{string(hashed), hex.EncodeToString(ns.IDHash[:]), hex.EncodeToString(nt.Hash[:])} {
		if strings.Contains(text, h) {
			t.Errorf("an error quotes a hash: %s", text)
		}
	}

	var dump strings.Builder
	for _, table := range []string{"app_user", "role", "user_role", "auth_identity", "user_session", "api_token", "setting"} {
		rows, err := d.Admin.Query(ctx, "SELECT row_to_json(t)::text FROM onm."+table+" t")
		ok(t, err)
		lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
		ok(t, err)
		dump.WriteString(strings.Join(lines, "\n"))
	}
	trace.mu.Lock()
	logged := trace.log.String()
	trace.mu.Unlock()
	for _, plain := range []string{pass, cookie, secret} {
		for _, form := range []string{plain, hex.EncodeToString([]byte(plain)), base64.StdEncoding.EncodeToString([]byte(plain))} {
			for where, content := range map[string]string{"column": dump.String(), "statement": logged, "error": text} {
				if strings.Contains(content, form) {
					t.Errorf("a %s holds the plaintext %q", where, plain)
				}
			}
		}
	}
	// The canaries did travel as hashes.
	for _, d := range []store.Digest{ns.IDHash, nt.Hash} {
		if !strings.Contains(dump.String(), hex.EncodeToString(d[:])) || !strings.Contains(logged, hex.EncodeToString(d[:])) {
			t.Error("a digest is missing from the dump or the trace")
		}
	}
}

// ADR-018: onm_readonly reads no hash; onm_maint deletes only what has a
// retention period; the application cannot change the roles.
func TestGrants(t *testing.T) {
	ctx, d, _ := start(t)
	conn, err := d.Admin.Acquire(ctx)
	ok(t, err)
	defer conn.Release()
	_, err = conn.Exec(ctx, "SET ROLE onm_readonly")
	ok(t, err)
	// The connection goes back to the pool.
	defer func() { _, _ = conn.Exec(context.WithoutCancel(ctx), "RESET ROLE") }()
	for table, hidden := range map[string]string{"app_user": "password_hash", "user_session": "id_hash", "api_token": "token_hash"} {
		for _, sql := range []string{"SELECT " + hidden + " FROM onm." + table, "SELECT * FROM onm." + table} {
			_, err := conn.Exec(ctx, sql)
			var pg *pgconn.PgError
			if !errors.As(err, &pg) || pg.Code != "42501" {
				t.Errorf("onm_readonly: %s: error = %v", sql, err)
			}
		}
		// Every other column stays readable.
		var columns string
		ok(t, d.Admin.QueryRow(ctx, `SELECT string_agg(quote_ident(attname), ', ') FROM pg_attribute
			WHERE attrelid = ('onm.' || $1::text)::regclass AND attnum > 0 AND NOT attisdropped AND attname <> $2`,
			table, hidden).Scan(&columns))
		if _, err := conn.Exec(ctx, "SELECT "+columns+" FROM onm."+table); err != nil {
			t.Errorf("onm_readonly: %s: %v", table, err)
		}
	}
	for _, table := range []string{"role", "user_role", "auth_identity"} {
		if _, err := conn.Exec(ctx, "SELECT * FROM onm."+table); err != nil {
			t.Errorf("onm_readonly: %s: %v", table, err)
		}
	}

	_, err = d.Maint.Exec(ctx, "DELETE FROM onm.user_session")
	ok(t, err)
	for _, table := range []string{"app_user", "role", "user_role", "auth_identity", "api_token"} {
		refused(t, ctx, d.Maint, "42501", "DELETE FROM onm."+table)
	}
	refused(t, ctx, d.App, "42501", "UPDATE onm.role SET permissions = '{}'")
	refused(t, ctx, d.App, "42501", "DELETE FROM onm.role")
	refused(t, ctx, d.App, "42501", "INSERT INTO onm.role (key, description, permissions) VALUES ('x', 'x', '{}')")
}

func TestMigrationDownAndUp(t *testing.T) {
	d := testdb.NewEmpty(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	fsys := fstest.MapFS{}
	for _, name := range []string{"0001_platform_init.sql", "0002_inventory_sites.sql", "0003_auth_init.sql"} {
		data, err := migrations.FS.ReadFile(name)
		ok(t, err)
		fsys[name] = &fstest.MapFile{Data: data}
	}
	o := migrate.Options{Env: "test", Logf: t.Logf}
	_, err := migrate.Up(ctx, d.Admin, fsys, o)
	ok(t, err)
	_, err = migrate.Down(ctx, d.Admin, fsys, 1, o)
	ok(t, err)
	if n := count(t, ctx, d.Admin, `SELECT count(*) FROM pg_tables WHERE schemaname = 'onm'
		AND tablename IN ('app_user', 'role', 'user_role', 'auth_identity', 'user_session', 'api_token')`); n != 0 {
		t.Errorf("%d tables left after down", n)
	}
	got, err := migrate.Up(ctx, d.Admin, fsys, o)
	if err != nil || len(got) != 1 {
		t.Fatalf("re-applied %v, error %v", got, err)
	}
}

func TestCompleteLogin(t *testing.T) {
	ctx, _, s := start(t)
	user := addUser(t, ctx, s, "login")
	now := time.Now().UTC().Truncate(time.Microsecond)
	_ = must[int](t)(s.RecordLoginFailure(ctx, user.ID))
	fail := errors.New("issuance failed")
	wantErr(t, "rollback", s.CompleteLogin(ctx, user.ID, fakeHash, now, func(*store.Queries) error {
		return fail
	}), fail)
	current := must[store.Credentials](t)(s.CredentialsByID(ctx, user.ID))
	if current.FailedLogins != 1 || current.User.LastLoginAt != nil {
		t.Fatal("failed issuance changed login bookkeeping")
	}

	replacement := fakeHash + "A"
	_ = must[store.User](t)(s.SetPassword(ctx, user.ID, replacement))
	wantErr(t, "stale credential", s.CompleteLogin(ctx, user.ID, fakeHash, now, func(*store.Queries) error {
		t.Fatal("stale credential reached session issuance")
		return nil
	}), store.ErrNotFound)
	digest := store.Hash("test session")
	ok(t, s.CompleteLogin(ctx, user.ID, replacement, now, func(q *store.Queries) error {
		_, err := q.CreateSession(ctx, store.NewSession{IDHash: digest, UserID: user.ID, CreatedAt: now, ExpiresAt: now.Add(time.Hour)})
		return err
	}))
	_ = must[store.Session](t)(s.GetSession(ctx, digest, now))
	current = must[store.Credentials](t)(s.CredentialsByID(ctx, user.ID))
	if current.FailedLogins != 0 || current.User.LastLoginAt == nil || !current.User.LastLoginAt.Equal(now) {
		t.Fatal("successful issuance did not update login bookkeeping")
	}
}

func TestWithVerifiedUser(t *testing.T) {
	ctx, d, s := start(t)
	user := addUser(t, ctx, s, "reauth")
	never := func(*store.Queries, pgx.Tx) error {
		t.Fatal("unverified change reached the callback")
		return nil
	}
	wantErr(t, "empty hash", s.WithVerifiedUser(ctx, user.ID, "", never), store.ErrNotFound)
	wantErr(t, "unknown user", s.WithVerifiedUser(ctx, uuid.New(), fakeHash, never), store.ErrNotFound)

	// A failing callback rolls back its writes with the lock.
	replacement := fakeHash + "B"
	fail := errors.New("audit failed")
	wantErr(t, "rollback", s.WithVerifiedUser(ctx, user.ID, fakeHash, func(q *store.Queries, tx pgx.Tx) error {
		if tx == nil {
			t.Fatal("callback received no transaction")
		}
		_ = must[store.User](t)(q.SetPassword(ctx, user.ID, replacement))
		return fail
	}), fail)
	if got := must[store.Credentials](t)(s.CredentialsByID(ctx, user.ID)); got.PasswordHash != fakeHash {
		t.Fatal("failed change kept its write")
	}

	// Writes through q and through tx commit together.
	ok(t, s.WithVerifiedUser(ctx, user.ID, fakeHash, func(q *store.Queries, tx pgx.Tx) error {
		if _, err := q.SetPassword(ctx, user.ID, replacement); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE onm.app_user SET display_name = 'changed in tx' WHERE id = $1`, user.ID)
		return err
	}))
	got := must[store.Credentials](t)(s.CredentialsByID(ctx, user.ID))
	if got.PasswordHash != replacement || got.User.DisplayName != "changed in tx" {
		t.Fatalf("committed change: hash %q, name %q", got.PasswordHash, got.User.DisplayName)
	}

	// The hash verified before the change no longer matches.
	wantErr(t, "stale credential", s.WithVerifiedUser(ctx, user.ID, fakeHash, never), store.ErrNotFound)

	// An account that is no longer active is refused even with the current hash.
	for _, status := range []string{"locked", "disabled"} {
		_, err := d.App.Exec(ctx, `UPDATE onm.app_user SET status = $2 WHERE id = $1`, user.ID, status)
		ok(t, err)
		wantErr(t, status, s.WithVerifiedUser(ctx, user.ID, replacement, never), store.ErrNotFound)
	}
}
