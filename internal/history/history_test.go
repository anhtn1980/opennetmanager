package history

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// fakeTx captures statements. Any other method of pgx.Tx panics, so Record
// cannot commit or roll back unnoticed.
type fakeTx struct {
	pgx.Tx
	calls [][]any
	err   error
}

func (f *fakeTx) Exec(_ context.Context, _ string, args ...any) (pgconn.CommandTag, error) {
	f.calls = append(f.calls, args)
	return pgconn.CommandTag{}, f.err
}

func change() Change {
	return Change{
		SiteID: uuid.New(), EntityType: "device", EntityID: uuid.New(), Op: OpUpdate,
		Changes:   map[string]Diff{"os_version": {Old: "17.6.4", New: "17.9.1"}},
		CauseType: CauseSystem,
	}
}

// stored returns the changes argument of the only statement.
func stored(t *testing.T, f *fakeTx) string {
	t.Helper()
	if len(f.calls) != 1 {
		t.Fatalf("%d statements, want 1", len(f.calls))
	}
	return f.calls[0][6].(string)
}

func sameJSON(t *testing.T, got, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal([]byte(got), &g); err != nil {
		t.Fatalf("%s: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("%s: %v", want, err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Errorf("changes = %s, want %s", got, want)
	}
}

func TestRecordOneStatement(t *testing.T) {
	f, c := &fakeTx{}, change()
	if err := NewRecorder().Record(context.Background(), f, c); err != nil {
		t.Fatal(err)
	}
	sameJSON(t, stored(t, f), `{"os_version": ["17.6.4", "17.9.1"]}`)
	args := f.calls[0]
	if id := args[0].(uuid.UUID); id.Version() != 7 {
		t.Errorf("id version %d, want 7", id.Version())
	}
	if at := args[1].(*time.Time); at != nil {
		t.Errorf("changed_at = %v, want the database clock", at)
	}
}

func TestRecordKeepsChangedAt(t *testing.T) {
	f, c := &fakeTx{}, change()
	c.ChangedAt = time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)
	c.Changes = nil
	var r Recorder // the zero value works
	if err := r.Record(context.Background(), f, c); err != nil {
		t.Fatal(err)
	}
	sameJSON(t, stored(t, f), `{}`)
	if at := f.calls[0][1].(*time.Time); at == nil || !at.Equal(c.ChangedAt) {
		t.Errorf("changed_at = %v, want %v", at, c.ChangedAt)
	}
}

func TestRecordRedacts(t *testing.T) {
	const canary = "Canary7f3a"
	r := NewRecorder(
		WithSecretFields(func(entityType, field string) bool { return entityType == "device" && field == "pin" }),
		// A second hook, and one that says no, never reveal anything.
		WithSecretFields(func(string, string) bool { return false }),
	)
	f, c := &fakeTx{}, change()
	c.Changes = map[string]Diff{
		"snmp_community":      {Old: canary, New: canary + "2"},
		"password":            {New: canary},
		"api_token":           {Old: map[string]any{"v": canary}, New: []string{canary}},
		"privateKey":          {Old: []byte(canary), New: 42},
		"secret":              {Old: false, New: true},
		"pin":                 {Old: canary, New: nil},
		"attributes":          {Old: nil, New: map[string]any{"auth_key": canary, "slot": 3}},
		"config_line":         {Old: "password=" + canary, New: "https://u:" + canary + "@example.net/"},
		"password_changed_at": {New: "2026-12-04T00:00:00Z"},
		"serial":              {Old: uint64(18446744073709551615), New: 1.5},
	}
	if err := r.Record(context.Background(), f, c); err != nil {
		t.Fatal(err)
	}
	got := stored(t, f)
	if strings.Contains(got, canary) || strings.Contains(got, "Q2FuYXJ5") { // base64 of "Canary"
		t.Fatalf("secret stored: %s", got)
	}
	sameJSON(t, got, `{
		"snmp_community": ["[REDACTED]", "[REDACTED]"],
		"password": [null, "[REDACTED]"],
		"api_token": ["[REDACTED]", "[REDACTED]"],
		"privateKey": ["[REDACTED]", "[REDACTED]"],
		"secret": [false, true],
		"pin": ["[REDACTED]", null],
		"attributes": [null, {"auth_key": "[REDACTED]", "slot": 3}],
		"config_line": ["password=[REDACTED]", "https://u:[REDACTED]@example.net/"],
		"password_changed_at": [null, "2026-12-04T00:00:00Z"],
		"serial": [18446744073709551615, 1.5]
	}`)
	if !strings.Contains(got, "18446744073709551615") {
		t.Errorf("large integer lost precision: %s", got)
	}
	if c.Changes["password"].New != canary {
		t.Error("the caller's value was modified")
	}

	// The extra field is secret for this entity type only.
	f, c = &fakeTx{}, change()
	c.EntityType, c.Changes = "vlan", map[string]Diff{"pin": {New: "7"}}
	if err := r.Record(context.Background(), f, c); err != nil {
		t.Fatal(err)
	}
	sameJSON(t, stored(t, f), `{"pin": [null, "7"]}`)
}

func TestRecordRejects(t *testing.T) {
	for name, edit := range map[string]func(*Change){
		"no site":       func(c *Change) { c.SiteID = uuid.Nil },
		"no entity":     func(c *Change) { c.EntityID = uuid.Nil },
		"no type":       func(c *Change) { c.EntityType = "" },
		"bad type":      func(c *Change) { c.EntityType = "Device" },
		"long type":     func(c *Change) { c.EntityType = strings.Repeat("a", 65) },
		"bad op":        func(c *Change) { c.Op = "upsert" },
		"no cause":      func(c *Change) { c.CauseType = "" },
		"empty field":   func(c *Change) { c.Changes = map[string]Diff{"": {New: 1}} },
		"unencodable":   func(c *Change) { c.Changes = map[string]Diff{"x": {New: make(chan int)}} },
		"unencodable 2": func(c *Change) { c.Changes = map[string]Diff{"password": {Old: func() {}}} },
	} {
		f, c := &fakeTx{}, change()
		edit(&c)
		if err := NewRecorder().Record(context.Background(), f, c); err == nil || len(f.calls) != 0 {
			t.Errorf("%s: error %v after %d statements; want a refusal before any", name, err, len(f.calls))
		}
	}
	if err := NewRecorder().Record(context.Background(), nil, change()); err == nil {
		t.Error("a nil transaction was accepted")
	}
}

func TestRecordReturnsDatabaseError(t *testing.T) {
	boom := errors.New("boom")
	if err := NewRecorder().Record(context.Background(), &fakeTx{err: boom}, change()); !errors.Is(err, boom) {
		t.Errorf("error = %v, want %v", err, boom)
	}
}
