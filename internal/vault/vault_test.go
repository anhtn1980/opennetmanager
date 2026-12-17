package vault

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/platform/config"
)

// memRepo is an in-memory Repository.
type memRepo struct {
	mu      sync.Mutex
	entries map[uuid.UUID]Entry
}

func newMemRepo() *memRepo { return &memRepo{entries: map[uuid.UUID]Entry{}} }

func clone(e Entry) Entry {
	e.WrappedDEK, e.Nonce, e.Ciphertext = slices.Clone(e.WrappedDEK), slices.Clone(e.Nonce), slices.Clone(e.Ciphertext)
	return e
}

func (m *memRepo) Insert(_ context.Context, e Entry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries[e.ID] = clone(e)
	return nil
}

func (m *memRepo) Get(_ context.Context, id uuid.UUID) (Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[id]
	if !ok {
		return Entry{}, ErrNotFound
	}
	return clone(e), nil
}

func (m *memRepo) List(_ context.Context, after uuid.UUID, limit int) ([]Entry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Entry
	for _, e := range m.entries {
		if bytes.Compare(e.ID[:], after[:]) > 0 {
			out = append(out, clone(e))
		}
	}
	slices.SortFunc(out, func(a, b Entry) int { return bytes.Compare(a.ID[:], b.ID[:]) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *memRepo) Replace(_ context.Context, e Entry, old int32) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.entries[e.ID]
	switch {
	case !ok:
		return ErrNotFound
	case cur.Version != old:
		return ErrConflict
	}
	m.entries[e.ID] = clone(e)
	return nil
}

func (m *memRepo) Rewrap(_ context.Context, id uuid.UUID, oldKEK, newKEK string, wrapped []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.entries[id]
	switch {
	case !ok:
		return ErrNotFound
	case cur.KEKID != oldKEK:
		return ErrConflict
	}
	cur.KEKID, cur.WrappedDEK = newKEK, slices.Clone(wrapped)
	m.entries[id] = cur
	return nil
}

func (m *memRepo) Delete(_ context.Context, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.entries[id]; !ok {
		return ErrNotFound
	}
	delete(m.entries, id)
	return nil
}

func (m *memRepo) edit(id uuid.UUID, fn func(*Entry)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := m.entries[id]
	fn(&e)
	m.entries[id] = e
}

type memAudit struct {
	records []audit.Record
	err     error
}

func (a *memAudit) Write(_ context.Context, r ...audit.Record) error {
	if a.err != nil {
		return a.err
	}
	a.records = append(a.records, r...)
	return nil
}

func testKey(t testing.TB) *Key {
	t.Helper()
	m := make([]byte, 32)
	if _, err := rand.Read(m); err != nil {
		t.Fatal(err)
	}
	k, err := DeriveKey(m)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func service(t testing.TB, repo Repository, sink AuditSink, key *Key, previous ...*Key) *Service {
	t.Helper()
	s, err := New(Options{Repository: repo, Audit: sink, Key: key, Previous: previous})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

var use = Reason{Action: ActionUse, ActorType: "system"}

func secret() []byte {
	return []byte(`{"auth_pass":"` + strings.Join([]string{"Amber", "Kestrel", "Orchard", "41"}, "-") + `"}`)
}

func TestDeriveKey(t *testing.T) {
	m := bytes.Repeat([]byte{7}, 32)
	a, err := DeriveKey(m)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := DeriveKey(slices.Clone(m))
	c, _ := DeriveKey(bytes.Repeat([]byte{8}, 32))
	if a.ID() != b.ID() || a.ID() == c.ID() || !strings.HasPrefix(a.ID(), "v1-") || len(a.ID()) != 19 {
		t.Errorf("kek ids %s %s %s", a.ID(), b.ID(), c.ID())
	}
	if bytes.Equal(a.kek, m) || len(a.kek) != 32 {
		t.Error("the KEK is not derived")
	}
	if _, err := DeriveKey(m[:31]); err == nil {
		t.Error("31-byte master key accepted")
	}
}

func TestRoundTripAndAudit(t *testing.T) {
	ctx, repo, sink, key := context.Background(), newMemRepo(), &memAudit{}, testKey(t)
	s := service(t, repo, sink, key)
	id, err := s.Store(ctx, PurposeDeviceCredential, secret())
	if err != nil {
		t.Fatal(err)
	}
	e, _ := repo.Get(ctx, id)
	if e.Provider != ProviderLocal || e.Algorithm != AlgorithmAESGCM || e.KEKID != key.ID() || e.Version != 1 ||
		len(e.Nonce) != 12 || len(e.WrappedDEK) != 12+32+16 || bytes.Contains(e.Ciphertext, secret()) {
		t.Errorf("stored entry = %+v", e)
	}
	run := uuid.New()
	got, err := s.Open(ctx, id, PurposeDeviceCredential, Reason{Action: ActionUse, ActorType: "system", JobRunID: &run, CorrelationID: "c1"})
	if err != nil || !bytes.Equal(got, secret()) {
		t.Fatalf("open = %q, %v", got, err)
	}
	Zero(got)
	if !bytes.Equal(got, make([]byte, len(got))) {
		t.Error("Zero left data")
	}
	if len(sink.records) != 1 {
		t.Fatalf("%d audit records", len(sink.records))
	}
	r := sink.records[0]
	if r.Action != ActionUse || r.TargetType != "vault_entry" || *r.TargetID != id || r.Outcome != "success" ||
		r.CorrelationID != "c1" || !strings.Contains(string(r.Details), run.String()) || bytes.Contains(r.Details, []byte("Amber")) {
		t.Errorf("audit record = %+v %s", r, r.Details)
	}

	if _, err := s.Open(ctx, id, PurposeMFATOTP, use); !errors.Is(err, ErrNotFound) {
		t.Errorf("wrong purpose: %v", err)
	}
	if r := sink.records[len(sink.records)-1]; len(sink.records) != 2 || r.Outcome != "denied" || *r.TargetID != id ||
		!strings.Contains(string(r.Details), `"purpose":"mfa_totp"`) {
		t.Errorf("wrong purpose audit = %+v %s", r, r.Details)
	}
	missing := uuid.New()
	if _, err := s.Open(ctx, missing, PurposeDeviceCredential, use); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing entry: %v", err)
	}
	if r := sink.records[len(sink.records)-1]; len(sink.records) != 3 || r.Outcome != "denied" || *r.TargetID != missing {
		t.Errorf("missing entry audit = %+v", r)
	}
	if _, err := s.Open(ctx, id, PurposeDeviceCredential, Reason{Action: "peek", ActorType: "system"}); err == nil {
		t.Error("unknown action accepted")
	}
	if _, err := s.Open(ctx, id, PurposeDeviceCredential, Reason{Action: ActionRead}); err == nil {
		t.Error("missing actor accepted")
	}
	if _, err := s.Store(ctx, "nope", secret()); err == nil {
		t.Error("unknown purpose accepted")
	}

	sink.err = errors.New("audit down")
	if got, err := s.Open(ctx, id, PurposeDeviceCredential, use); err == nil || got != nil {
		t.Errorf("open without audit = %q, %v", got, err)
	}
	if _, err := s.Open(ctx, missing, PurposeDeviceCredential, use); !errors.Is(err, ErrNotFound) || !errors.Is(err, sink.err) {
		t.Errorf("failed open without audit: %v", err)
	}
	sink.err = nil

	if err := s.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, id, PurposeDeviceCredential, use); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted: %v", err)
	}
}

// The associated data binds a ciphertext to id, purpose and version.
func TestCiphertextIsBoundToItsRow(t *testing.T) {
	ctx, repo, sink := context.Background(), newMemRepo(), &memAudit{}
	s := service(t, repo, sink, testKey(t))
	a, _ := s.Store(ctx, PurposeDeviceCredential, secret())
	b, _ := s.Store(ctx, PurposeDeviceCredential, []byte(`{"auth_pass":"other"}`))
	ea, _ := repo.Get(ctx, a)

	repo.edit(b, func(e *Entry) { e.Ciphertext, e.Nonce = ea.Ciphertext, ea.Nonce })
	if _, err := s.Open(ctx, b, PurposeDeviceCredential, use); !errors.Is(err, ErrDecrypt) {
		t.Errorf("ciphertext moved to another row: %v", err)
	}
	repo.edit(b, func(e *Entry) { e.WrappedDEK = ea.WrappedDEK })
	if _, err := s.Open(ctx, b, PurposeDeviceCredential, use); !errors.Is(err, ErrDecrypt) {
		t.Errorf("ciphertext and wrapped key moved to another row: %v", err)
	}
	if last := sink.records[len(sink.records)-1]; last.Outcome != "error" {
		t.Errorf("failed open audited as %s", last.Outcome)
	}

	repo.edit(a, func(e *Entry) { e.Purpose = PurposePluginSecret })
	if _, err := s.Open(ctx, a, PurposePluginSecret, use); !errors.Is(err, ErrDecrypt) {
		t.Errorf("purpose changed: %v", err)
	}
	repo.edit(a, func(e *Entry) { e.Purpose = PurposeDeviceCredential; e.Version = 2 })
	if _, err := s.Open(ctx, a, PurposeDeviceCredential, use); !errors.Is(err, ErrDecrypt) {
		t.Errorf("version changed: %v", err)
	}
	repo.edit(a, func(e *Entry) { e.Version = 1; e.Ciphertext[0] ^= 1 })
	if _, err := s.Open(ctx, a, PurposeDeviceCredential, use); !errors.Is(err, ErrDecrypt) {
		t.Errorf("ciphertext altered: %v", err)
	}
}

func TestWrongKey(t *testing.T) {
	ctx, repo, sink := context.Background(), newMemRepo(), &memAudit{}
	ka, kb := testKey(t), testKey(t)
	id, _ := service(t, repo, sink, ka).Store(ctx, PurposeDeviceCredential, secret())
	other := service(t, repo, sink, kb)
	if _, err := other.Open(ctx, id, PurposeDeviceCredential, use); !errors.Is(err, ErrUnknownKEK) {
		t.Errorf("entry of another key: %v", err)
	}
	repo.edit(id, func(e *Entry) { e.KEKID = kb.ID() })
	if _, err := other.Open(ctx, id, PurposeDeviceCredential, use); !errors.Is(err, ErrDecrypt) {
		t.Errorf("wrong KEK under the right id: %v", err)
	}
}

// A re-wrap moves DEKs to the new key without touching the ciphertexts.
func TestRewrap(t *testing.T) {
	ctx, repo, sink := context.Background(), newMemRepo(), &memAudit{}
	ka, kb := testKey(t), testKey(t)
	sa := service(t, repo, sink, ka)
	var ids []uuid.UUID
	for range 3 {
		id, _ := sa.Store(ctx, PurposeNotificationSecret, secret())
		ids = append(ids, id)
	}
	before := map[uuid.UUID]Entry{}
	for _, id := range ids {
		before[id], _ = repo.Get(ctx, id)
	}
	rep, err := service(t, repo, sink, kb, ka).Rewrap(ctx)
	if err != nil || rep.Rewrapped != 3 || rep.Current != 0 {
		t.Fatalf("rewrap = %+v, %v", rep, err)
	}
	onlyB := service(t, repo, sink, kb)
	for _, id := range ids {
		e, _ := repo.Get(ctx, id)
		old := before[id]
		if e.KEKID != kb.ID() || !bytes.Equal(e.Ciphertext, old.Ciphertext) || !bytes.Equal(e.Nonce, old.Nonce) ||
			bytes.Equal(e.WrappedDEK, old.WrappedDEK) || e.Version != old.Version {
			t.Errorf("entry %s after rewrap = %+v", id, e)
		}
		if got, err := onlyB.Open(ctx, id, PurposeNotificationSecret, use); err != nil || !bytes.Equal(got, secret()) {
			t.Errorf("open with the new key only: %q %v", got, err)
		}
		if _, err := sa.Open(ctx, id, PurposeNotificationSecret, use); !errors.Is(err, ErrUnknownKEK) {
			t.Errorf("old key still opens: %v", err)
		}
	}
	if rep, err := service(t, repo, sink, kb, ka).Rewrap(ctx); err != nil || rep.Rewrapped != 0 || rep.Current != 3 {
		t.Errorf("second rewrap = %+v, %v", rep, err)
	}
	if _, err := service(t, repo, sink, testKey(t)).Rewrap(ctx); !errors.Is(err, ErrUnknownKEK) {
		t.Errorf("rewrap without the old key: %v", err)
	}
}

func TestRotate(t *testing.T) {
	ctx, repo, sink := context.Background(), newMemRepo(), &memAudit{}
	s := service(t, repo, sink, testKey(t))
	id, _ := s.Store(ctx, PurposeDeviceCredential, secret())
	old, _ := repo.Get(ctx, id)
	if err := s.Rotate(ctx, id, PurposeDeviceCredential, []byte(`{"auth_pass":"new"}`)); err != nil {
		t.Fatal(err)
	}
	e, _ := repo.Get(ctx, id)
	if e.Version != 2 || bytes.Equal(e.WrappedDEK, old.WrappedDEK) {
		t.Errorf("rotated entry = %+v", e)
	}
	if got, err := s.Open(ctx, id, PurposeDeviceCredential, use); err != nil || string(got) != `{"auth_pass":"new"}` {
		t.Errorf("open rotated = %q %v", got, err)
	}
	repo.edit(id, func(x *Entry) { x.Ciphertext, x.Nonce, x.WrappedDEK = old.Ciphertext, old.Nonce, old.WrappedDEK })
	if _, err := s.Open(ctx, id, PurposeDeviceCredential, use); !errors.Is(err, ErrDecrypt) {
		t.Errorf("old ciphertext under the new version: %v", err)
	}
	if err := s.Rotate(ctx, id, PurposeMFATOTP, secret()); !errors.Is(err, ErrNotFound) {
		t.Errorf("rotate with the wrong purpose: %v", err)
	}
}

func TestVerify(t *testing.T) {
	ctx, repo, sink := context.Background(), newMemRepo(), &memAudit{}
	s := service(t, repo, sink, testKey(t))
	for range 3 {
		if _, err := s.Store(ctx, PurposeDeviceCredential, secret()); err != nil {
			t.Fatal(err)
		}
	}
	ref := "kms://x"
	_ = repo.Insert(ctx, Entry{ID: uuid.New(), Purpose: PurposePluginSecret, Provider: ProviderExternal, ExternalRef: &ref, Version: 1})
	list, _ := repo.List(ctx, uuid.Nil, 10)
	for _, e := range list {
		if e.Provider == ProviderLocal {
			repo.edit(e.ID, func(x *Entry) { x.Ciphertext[0] ^= 1 })
			break
		}
	}
	canary, err := s.StoreCanary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	rep, err := s.Verify(ctx, Reason{ActorType: "system"})
	if err != nil || rep != (VerifyReport{Total: 5, OK: 3, Failed: 1, External: 1, Canaries: 1}) {
		t.Errorf("verify = %+v, %v", rep, err)
	}
	if last := sink.records[len(sink.records)-1]; last.Action != "vault.verify" || last.Outcome != "error" {
		t.Errorf("verify audit = %+v", last)
	}

	// A key-check entry that decrypts to anything but the known text fails.
	other := []byte("not the key check")
	e, _ := repo.Get(ctx, canary)
	if err := seal(rand.Reader, testKeyOf(s), &e, other); err != nil {
		t.Fatal(err)
	}
	_ = repo.Replace(ctx, e, e.Version)
	if rep, err := s.Verify(ctx, Reason{ActorType: "system"}); err != nil || rep.Failed != 2 || rep.Canaries != 0 {
		t.Errorf("altered key check: %+v, %v", rep, err)
	}
}

func testKeyOf(s *Service) *Key { return s.current }

func writeKey(t *testing.T, content []byte, mode os.FileMode) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "master.key")
	if err := os.WriteFile(p, content, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadMasterKeyFile(t *testing.T) {
	// Fixed bytes, so that no run draws a key whose last byte is a line break.
	raw := bytes.Repeat([]byte{0x5A, 0xC3}, 16)
	want, _ := DeriveKey(raw)
	for _, mode := range []os.FileMode{0o400, 0o600} {
		k, err := LoadMasterKey(config.MasterKey{File: writeKey(t, raw, mode)}, config.EnvProd)
		if err != nil || k.ID() != want.ID() {
			t.Errorf("mode %04o: %v", mode, err)
		}
	}
	// A text key may end with a line break; binary material is used as stored.
	line := []byte(base64.StdEncoding.EncodeToString(raw))
	lineKey, _ := DeriveKey(line)
	for _, ending := range []string{"", "\n", "\r\n"} {
		k, err := LoadMasterKey(config.MasterKey{File: writeKey(t, append(slices.Clone(line), ending...), 0o400)}, config.EnvProd)
		if err != nil || k.ID() != lineKey.ID() {
			t.Errorf("text key ending %q: %v", ending, err)
		}
	}
	for _, last := range []byte{'\n', '\r'} {
		binary := append(bytes.Repeat([]byte{0xA5}, 31), last)
		binaryKey, _ := DeriveKey(binary)
		k, err := LoadMasterKey(config.MasterKey{File: writeKey(t, binary, 0o400)}, config.EnvProd)
		if err != nil || k.ID() != binaryKey.ID() {
			t.Errorf("binary key ending in %#x: %v", last, err)
		}
	}
	withBreak := append(bytes.Repeat([]byte{0xA5}, 32), '\n')
	breakKey, _ := DeriveKey(withBreak)
	if k, err := LoadMasterKey(config.MasterKey{File: writeKey(t, withBreak, 0o400)}, config.EnvProd); err != nil || k.ID() != breakKey.ID() {
		t.Errorf("binary key with a final line break was changed: %v", err)
	}
	for _, mode := range []os.FileMode{0o640, 0o644, 0o604, 0o444, 0o700, 0o660, 0o200} {
		if _, err := LoadMasterKey(config.MasterKey{File: writeKey(t, raw, mode)}, config.EnvProd); err == nil {
			t.Errorf("mode %04o accepted", mode)
		}
	}
	bad := map[string]string{
		"missing":   filepath.Join(t.TempDir(), "none"),
		"empty":     writeKey(t, nil, 0o400),
		"newline":   writeKey(t, []byte("\n"), 0o400),
		"short":     writeKey(t, raw[:31], 0o400),
		"short+nl":  writeKey(t, append(slices.Clone(line[:31]), '\n'), 0o400),
		"too large": writeKey(t, bytes.Repeat([]byte{1}, 5000), 0o400),
		"directory": t.TempDir(),
	}
	for name, p := range bad {
		_, err := LoadMasterKey(config.MasterKey{File: p}, config.EnvProd)
		if err == nil {
			t.Errorf("%s accepted", name)
			continue
		}
		if strings.Contains(err.Error(), string(raw[:8])) {
			t.Errorf("%s: error shows key material", name)
		}
	}
}

func TestLoadMasterKeyOwner(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("changing a file's owner needs root")
	}
	p := writeKey(t, bytes.Repeat([]byte{3}, 32), 0o400)
	if err := os.Chown(p, 65534, 65534); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadMasterKey(config.MasterKey{File: p}, config.EnvProd); err == nil || !strings.Contains(err.Error(), "uid 65534") {
		t.Errorf("file of another user: %v", err)
	}
}

func TestLoadMasterKeySources(t *testing.T) {
	value := strings.Repeat("k", 40)
	if _, err := LoadMasterKey(config.MasterKey{EnvValue: config.NewSecret(value)}, config.EnvDev); err != nil {
		t.Errorf("environment key in dev: %v", err)
	}
	for _, env := range []config.Env{config.EnvProd, config.EnvTest} {
		if _, err := LoadMasterKey(config.MasterKey{EnvValue: config.NewSecret(value)}, env); err == nil {
			t.Errorf("environment key accepted in %s", env)
		}
	}
	if _, err := LoadMasterKey(config.MasterKey{EnvValue: config.NewSecret("short")}, config.EnvDev); err == nil || strings.Contains(err.Error(), "short") {
		t.Errorf("short environment key: %v", err)
	}
	both := config.MasterKey{File: writeKey(t, bytes.Repeat([]byte{1}, 32), 0o400), EnvValue: config.NewSecret(value)}
	if _, err := LoadMasterKey(both, config.EnvDev); err == nil {
		t.Error("file and environment both accepted")
	}
	if _, err := LoadMasterKey(config.MasterKey{}, config.EnvDev); err == nil {
		t.Error("no key accepted")
	}
}

// BenchmarkOpen measures the decrypt overhead of one secret: unwrap the DEK
// and open the ciphertext (SPEC-004: ≤ 1 ms).
func BenchmarkOpen(b *testing.B) {
	key := testKey(b)
	e := Entry{ID: uuid.New(), Purpose: PurposeDeviceCredential, Version: 1}
	if err := seal(rand.Reader, key, &e, secret()); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		p, err := open(key, e)
		if err != nil {
			b.Fatal(err)
		}
		Zero(p)
	}
}
