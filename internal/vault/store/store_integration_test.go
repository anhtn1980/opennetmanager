//go:build integration

package store_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
	"github.com/anhtn1980/opennetmanager/internal/platform/partman"
	"github.com/anhtn1980/opennetmanager/internal/vault"
	"github.com/anhtn1980/opennetmanager/internal/vault/store"
	"github.com/anhtn1980/opennetmanager/test/canary"
)

type env struct {
	ctx   context.Context
	db    *testdb.DB
	store *store.Store
	audit *audit.Writer
	key   *vault.Key
	svc   *vault.Service
}

func key(t *testing.T, b byte) *vault.Key {
	t.Helper()
	k, err := vault.DeriveKey(bytes.Repeat([]byte{b}, 32))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func start(t *testing.T) *env {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)
	d := testdb.New(t)
	registry, err := metrics.New()
	if err != nil {
		t.Fatal(err)
	}
	partitions, err := partman.New(d.Maint, registry)
	if err != nil {
		t.Fatal(err)
	}
	if err := audit.RegisterPartitions(partitions); err != nil {
		t.Fatal(err)
	}
	if _, err := partitions.EnsurePartitions(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	e := &env{ctx: ctx, db: d, store: store.New(d.App), audit: audit.NewWriter(d.App), key: key(t, 1)}
	e.svc = e.service(t, e.key)
	return e
}

func (e *env) service(t *testing.T, k *vault.Key, previous ...*vault.Key) *vault.Service {
	t.Helper()
	s, err := vault.New(vault.Options{Repository: e.store, Audit: e.audit, Key: k, Previous: previous})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func refused(t *testing.T, ctx context.Context, p *pgxpool.Pool, code, sql string, args ...any) {
	t.Helper()
	_, err := p.Exec(ctx, sql, args...)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != code {
		t.Errorf("%s: error = %v, want SQLSTATE %s", sql, err, code)
	}
}

var use = vault.Reason{Action: vault.ActionUse, ActorType: "system"}

// AC-7: SNMPv3, SSH and webhook secrets stored through the vault never appear
// in a full data dump, in clear or encoded.
func TestSecretsNeverLeaveTheVault(t *testing.T) {
	e := start(t)
	c := canary.NewSet()
	snmp := `{"auth_pass":"` + c.Secret("snmp auth") + `","priv_pass":"` + c.Secret("snmp priv") + `"}`
	ssh := `{"private_key":` + jsonString(c.PrivateKeyPEM()) + `,"passphrase":"` + c.Secret("ssh passphrase") + `"}`
	hook := `{"hmac_secret":"` + c.Secret("webhook secret") + `","url":"https://hooks.example/` + c.Secret("webhook path token") + `"}`
	plain := map[vault.Purpose]string{
		vault.PurposeDeviceCredential:   snmp,
		vault.PurposePluginSecret:       ssh,
		vault.PurposeNotificationSecret: hook,
	}
	ids := map[vault.Purpose]uuid.UUID{}
	for p, s := range plain {
		id, err := e.svc.Store(e.ctx, p, []byte(s))
		if err != nil {
			t.Fatal(err)
		}
		ids[p] = id
	}
	for p, id := range ids {
		got, err := e.svc.Open(e.ctx, id, p, use)
		if err != nil || string(got) != plain[p] {
			t.Fatalf("open %s: %v", p, err)
		}
		vault.Zero(got)
	}
	c.AssertCleanDump(t, e.ctx, canary.Dump{DSN: e.db.OwnerDSN})

	var n int
	if err := e.db.App.QueryRow(e.ctx, `SELECT count(*) FROM onm.audit_record WHERE action = 'credential.use' AND target_type = 'vault_entry'`).Scan(&n); err != nil || n != 3 {
		t.Errorf("credential.use records = %d, %v", n, err)
	}
}

func jsonString(s string) string {
	var b bytes.Buffer
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\n':
			b.WriteString(`\n`)
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// A ciphertext copied into another row does not open there.
func TestRowMoveFails(t *testing.T) {
	e := start(t)
	a, err := e.svc.Store(e.ctx, vault.PurposeDeviceCredential, []byte(`{"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	b, err := e.svc.Store(e.ctx, vault.PurposeDeviceCredential, []byte(`{"b":2}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Owner.Exec(e.ctx, `UPDATE onm.vault_entry AS t SET wrapped_dek = s.wrapped_dek, nonce = s.nonce, ciphertext = s.ciphertext
		FROM onm.vault_entry AS s WHERE s.id = $1 AND t.id = $2`, a, b); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Open(e.ctx, b, vault.PurposeDeviceCredential, use); !errors.Is(err, vault.ErrDecrypt) {
		t.Errorf("moved row: %v", err)
	}
	var outcome string
	if err := e.db.App.QueryRow(e.ctx, `SELECT outcome FROM onm.audit_record WHERE target_id = $1 ORDER BY seq DESC LIMIT 1`, b).Scan(&outcome); err != nil || outcome != "error" {
		t.Errorf("failed open audited as %q, %v", outcome, err)
	}
}

// A re-wrap changes kek_id and wrapped_dek only.
func TestRewrapInDatabase(t *testing.T) {
	e := start(t)
	id, err := e.svc.Store(e.ctx, vault.PurposeDeviceCredential, []byte(`{"x":1}`))
	if err != nil {
		t.Fatal(err)
	}
	before, err := e.store.Get(e.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	next := key(t, 2)
	rep, err := e.service(t, next, e.key).Rewrap(e.ctx)
	if err != nil || rep.Rewrapped != 1 {
		t.Fatalf("rewrap = %+v %v", rep, err)
	}
	after, err := e.store.Get(e.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if after.KEKID != next.ID() || !bytes.Equal(after.Ciphertext, before.Ciphertext) || !bytes.Equal(after.Nonce, before.Nonce) ||
		bytes.Equal(after.WrappedDEK, before.WrappedDEK) || after.Version != 1 || after.RotatedAt != nil {
		t.Errorf("after rewrap = %+v", after)
	}
	var count int
	if err := e.db.App.QueryRow(e.ctx, `SELECT count(*) FROM onm.vault_entry WHERE kek_id = $1`, next.ID()).Scan(&count); err != nil || count != 1 {
		t.Errorf("entries on the new key = %d, %v", count, err)
	}
	if got, err := e.service(t, next).Open(e.ctx, id, vault.PurposeDeviceCredential, use); err != nil || string(got) != `{"x":1}` {
		t.Errorf("open with the new key: %q %v", got, err)
	}
	if err := e.store.Rewrap(e.ctx, id, e.key.ID(), next.ID(), after.WrappedDEK); !errors.Is(err, vault.ErrConflict) {
		t.Errorf("rewrap from a stale key id: %v", err)
	}
}

func TestRotateAndDelete(t *testing.T) {
	e := start(t)
	id, err := e.svc.Store(e.ctx, vault.PurposeMFATOTP, []byte(`{"seed":"a"}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Rotate(e.ctx, id, vault.PurposeMFATOTP, []byte(`{"seed":"b"}`)); err != nil {
		t.Fatal(err)
	}
	got, err := e.store.Get(e.ctx, id)
	if err != nil || got.Version != 2 || got.RotatedAt == nil {
		t.Errorf("rotated = %+v %v", got, err)
	}
	stale := got
	stale.Version = 3
	if err := e.store.Replace(e.ctx, stale, 1); !errors.Is(err, vault.ErrConflict) {
		t.Errorf("replace from a stale version: %v", err)
	}
	if err := e.svc.Delete(e.ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Delete(e.ctx, id); !errors.Is(err, vault.ErrNotFound) {
		t.Errorf("second delete: %v", err)
	}
	if err := e.store.Replace(e.ctx, got, 2); !errors.Is(err, vault.ErrNotFound) {
		t.Errorf("replace deleted: %v", err)
	}
}

func TestVerifyCounts(t *testing.T) {
	e := start(t)
	for range 3 {
		if _, err := e.svc.Store(e.ctx, vault.PurposeDeviceCredential, []byte(`{}`)); err != nil {
			t.Fatal(err)
		}
	}
	rep, err := e.svc.Verify(e.ctx, vault.Reason{ActorType: "system"})
	if err != nil || rep != (vault.VerifyReport{Total: 3, OK: 3}) {
		t.Errorf("verify = %+v %v", rep, err)
	}
	rep, err = e.service(t, key(t, 9)).Verify(e.ctx, vault.Reason{ActorType: "system"})
	if err != nil || rep.Failed != 3 {
		t.Errorf("verify with another key = %+v %v", rep, err)
	}
}

func TestSchemaRules(t *testing.T) {
	e := start(t)
	id, err := e.svc.Store(e.ctx, vault.PurposeDeviceCredential, []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	refused(t, e.ctx, e.db.App, "23514", `UPDATE onm.vault_entry SET ciphertext = NULL WHERE id = $1`, id)
	refused(t, e.ctx, e.db.App, "23514", `UPDATE onm.vault_entry SET purpose = 'other' WHERE id = $1`, id)
	refused(t, e.ctx, e.db.App, "23514", `UPDATE onm.vault_entry SET provider = 'external' WHERE id = $1`, id)
	refused(t, e.ctx, e.db.App, "23514", `UPDATE onm.vault_entry SET version = 0 WHERE id = $1`, id)
	if _, err := e.db.App.Exec(e.ctx, `INSERT INTO onm.vault_entry (id, purpose, provider, algorithm, kek_id, external_ref)
		VALUES ($1, 'plugin_secret', 'external', 'none', 'none', 'kms://key/1')`, uuid.New()); err != nil {
		t.Errorf("external entry: %v", err)
	}

	// The read-only role sees metadata, never key material (ADR-018).
	conn, err := e.db.Admin.Acquire(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	defer func() { _, _ = conn.Exec(context.WithoutCancel(e.ctx), "RESET ROLE") }()
	if _, err := conn.Exec(e.ctx, `SET ROLE onm_readonly`); err != nil {
		t.Fatal(err)
	}
	var purpose string
	if err := conn.QueryRow(e.ctx, `SELECT purpose FROM onm.vault_entry WHERE id = $1`, id).Scan(&purpose); err != nil || purpose != "device_credential" {
		t.Errorf("read-only metadata: %q %v", purpose, err)
	}
	for _, col := range []string{"ciphertext", "wrapped_dek", "nonce", "*"} {
		var pg *pgconn.PgError
		_, err := conn.Exec(e.ctx, `SELECT `+col+` FROM onm.vault_entry`)
		if !errors.As(err, &pg) || pg.Code != "42501" {
			t.Errorf("read-only SELECT %s: %v", col, err)
		}
	}

	// app_user.mfa_vault_entry_id refers to an entry.
	user := uuid.New()
	if _, err := e.db.Owner.Exec(e.ctx, `INSERT INTO onm.app_user (id, username, display_name, status, mfa_vault_entry_id)
		VALUES ($1, 'totp-user', 'TOTP user', 'active', $2)`, user, id); err != nil {
		t.Errorf("user referring to an entry: %v", err)
	}
	refused(t, e.ctx, e.db.Owner, "23503", `UPDATE onm.app_user SET mfa_vault_entry_id = $2 WHERE id = $1`, user, uuid.New())
	refused(t, e.ctx, e.db.App, "23503", `DELETE FROM onm.vault_entry WHERE id = $1`, id)
}
