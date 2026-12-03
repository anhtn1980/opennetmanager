//go:build integration

package settings_test

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
	"github.com/anhtn1980/opennetmanager/internal/platform/settings"
)

// TEMPORARY: fail on purpose so that go test prints the verbose log in CI.
// Removed by the next commit.
func TestMain(m *testing.M) {
	flag.Parse()
	if err := flag.Set("test.v", "true"); err != nil {
		panic(err)
	}
	code := m.Run()
	fmt.Println("EVIDENCE RUN: tests exit code", code, "- failing on purpose")
	os.Exit(1)
}

type sink struct {
	mu     sync.Mutex
	events []settings.AuditEvent
	err    error
}

func (s *sink) SettingChanged(_ context.Context, e settings.AuditEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	s.events = append(s.events, e)
	return nil
}

func testContext(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	return ctx
}

func newDB(t *testing.T) *testdb.DB {
	t.Helper()
	d := testdb.New(t)
	// updated_by gets a foreign key to app_user in a later migration. These
	// tests are about the settings service and use arbitrary actor ids.
	if _, err := d.Owner.Exec(testContext(t), `DO $$
		DECLARE c text;
		BEGIN
		  FOR c IN SELECT conname FROM pg_constraint WHERE conrelid = 'onm.setting'::regclass AND contype = 'f' LOOP
		    EXECUTE format('ALTER TABLE onm.setting DROP CONSTRAINT %I', c);
		  END LOOP;
		END $$`); err != nil {
		t.Fatal(err)
	}
	return d
}

func start(t *testing.T, d *testdb.DB, a settings.AuditSink) *settings.Service {
	t.Helper()
	s, err := settings.New(testContext(t), d.App, a)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func value(t *testing.T, s *settings.Service, name string) string {
	t.Helper()
	e, err := s.GetSystem(testContext(t), name)
	if err != nil {
		t.Error(err)
	}
	return string(e.Value)
}

func TestInstanceIDStableAcrossRestarts(t *testing.T) {
	ctx, d := testContext(t), testdb.New(t)
	var wg sync.WaitGroup
	ids := make([]string, 3)
	errs := make([]error, len(ids))
	for i := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, err := settings.New(ctx, d.App, &sink{})
			if err == nil {
				ids[i], err = settings.Value[string](ctx, s, settings.InstanceID)
			}
			errs[i] = err
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	restarted, err := settings.Value[string](ctx, start(t, d, &sink{}), settings.InstanceID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := uuid.Parse(restarted); err != nil {
		t.Fatalf("instance.id = %q: %v", restarted, err)
	}
	for _, id := range ids {
		if id != restarted {
			t.Errorf("instance.id = %q, want %q", id, restarted)
		}
	}
}

func TestSetStoresAuditsAndNotifies(t *testing.T) {
	ctx, d, a := testContext(t), newDB(t), &sink{}
	s, actor := start(t, d, a), uuid.New()
	var changed []string
	cancel := s.Subscribe(func(name string) { changed = append(changed, name+"="+value(t, s, name)) })

	// Fill the cache, so that the write has to replace it.
	if got := value(t, s, settings.RetentionAuditMonths); got != "13" {
		t.Fatalf("default = %s", got)
	}
	e, err := s.Set(ctx, &actor, settings.RetentionAuditMonths, 24)
	if err != nil {
		t.Fatal(err)
	}
	if string(e.Value) != "24" || e.UpdatedBy == nil || *e.UpdatedBy != actor || e.UpdatedAt == nil {
		t.Fatalf("Set returned %+v", e)
	}
	got, err := s.Get(ctx, settings.RetentionAuditMonths)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Value) != "24" || got.UpdatedBy == nil || *got.UpdatedBy != actor ||
		got.UpdatedAt == nil || !got.UpdatedAt.Equal(*e.UpdatedAt) {
		t.Errorf("Get = %+v", got)
	}
	if got := value(t, start(t, d, a), settings.RetentionAuditMonths); got != "24" {
		t.Errorf("after restart = %s, want 24", got)
	}

	cancel()
	second, err := s.Set(ctx, nil, settings.RetentionAuditMonths, 36)
	if err != nil {
		t.Fatal(err)
	}
	if second.UpdatedBy != nil || second.UpdatedAt == nil || !second.UpdatedAt.After(*e.UpdatedAt) {
		t.Errorf("second Set returned %+v", second)
	}
	if want := []string{"retention.audit_months=24"}; !slices.Equal(changed, want) {
		t.Errorf("notifications = %v, want %v", changed, want)
	}
	if len(a.events) != 2 {
		t.Fatalf("%d audit events, want 2", len(a.events))
	}
	first := a.events[0]
	if first.Action != "settings.update" || first.Key != settings.RetentionAuditMonths ||
		first.ActorUserID == nil || *first.ActorUserID != actor ||
		string(first.Before) != "13" || string(first.After) != "24" {
		t.Errorf("audit event = %+v", first)
	}
}

func TestRejectedWritesChangeNothing(t *testing.T) {
	ctx, d, a := testContext(t), newDB(t), &sink{}
	s := start(t, d, a)
	notified := 0
	s.Subscribe(func(string) { notified++ })

	if _, err := s.Set(ctx, nil, settings.RetentionAuditMonths, 11); !errors.Is(err, settings.ErrInvalidValue) {
		t.Errorf("invalid value: %v", err)
	}
	if _, err := s.Set(ctx, nil, settings.SetupCompleted, true); !errors.Is(err, settings.ErrUnknownKey) {
		t.Errorf("internal key: %v", err)
	}
	stale := errors.New("stale")
	if _, err := s.Set(ctx, nil, settings.AuthViewerExport, true, func(current settings.Entry) error {
		if string(current.Value) != "false" || current.UpdatedAt != nil {
			t.Errorf("precondition saw %+v", current)
		}
		return stale
	}); !errors.Is(err, stale) {
		t.Errorf("precondition: %v", err)
	}
	a.err = errors.New("audit unavailable")
	if _, err := s.Set(ctx, nil, settings.AuthViewerExport, true); !errors.Is(err, a.err) {
		t.Errorf("audit failure: %v", err)
	}

	var rows int
	if err := d.App.QueryRow(ctx, "SELECT count(*) FROM setting WHERE key <> $1", settings.InstanceID).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 || notified != 0 || len(a.events) != 0 {
		t.Errorf("%d rows, %d notifications, %d audit events; want none", rows, notified, len(a.events))
	}
	if got := value(t, s, settings.AuthViewerExport); got != "false" {
		t.Errorf("value = %s", got)
	}
}

func TestInternalKeysThroughServerCode(t *testing.T) {
	ctx, d, a := testContext(t), newDB(t), &sink{}
	s := start(t, d, a)
	if _, err := s.SetSystem(ctx, nil, settings.SetupTokenHash, "canary-hash"); err != nil {
		t.Fatal(err)
	}
	if got := value(t, s, settings.SetupTokenHash); got != `"canary-hash"` {
		t.Errorf("value = %s", got)
	}
	list, err := s.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range list {
		if e.Internal || e.Name == settings.InstanceID || strings.HasPrefix(e.Name, "setup.") {
			t.Errorf("List contains %s", e.Name)
		}
	}
	if len(a.events) != 1 {
		t.Fatalf("%d audit events, want 1", len(a.events))
	}
	if e := a.events[0]; strings.Contains(string(e.Before)+string(e.After), "canary") {
		t.Errorf("audit event carries the hash: %s -> %s", e.Before, e.After)
	}
}

func TestUpdateIsAtomic(t *testing.T) {
	ctx, d, a := testContext(t), newDB(t), &sink{}
	s := start(t, d, a)
	value(t, s, settings.SetupCompleted)

	abort := errors.New("abort")
	write := func(result error) error {
		return s.Update(ctx, nil, func(tx *settings.Tx) error {
			if _, err := tx.DB.Exec(ctx, "INSERT INTO setting (key, value) VALUES ('test.other', '1')"); err != nil {
				return err
			}
			if err := tx.Set(ctx, settings.SetupCompleted, true); err != nil {
				return err
			}
			return result
		})
	}
	if err := write(abort); !errors.Is(err, abort) {
		t.Fatalf("aborted update: %v", err)
	}
	if got := value(t, s, settings.SetupCompleted); got != "false" {
		t.Errorf("after rollback = %s", got)
	}
	// The same insert succeeds again only if the first one was rolled back.
	if err := write(nil); err != nil {
		t.Fatal(err)
	}
	if got := value(t, s, settings.SetupCompleted); got != "true" {
		t.Errorf("after commit = %s", got)
	}
}

func TestConcurrentWritesAreSerialised(t *testing.T) {
	ctx, d, a := testContext(t), newDB(t), &sink{}
	s := start(t, d, a)
	const writers = 8
	var wg sync.WaitGroup
	errs := make([]error, writers)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = s.Set(ctx, nil, settings.RetentionAuditMonths, 20+i)
		}()
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	if len(a.events) != writers {
		t.Fatalf("%d audit events, want %d", len(a.events), writers)
	}
	// The events form one chain: each write replaced the value of the one before.
	previous := "13"
	for _, e := range a.events {
		if string(e.Before) != previous {
			t.Errorf("before = %s, want %s", e.Before, previous)
		}
		previous = string(e.After)
	}
	if got := value(t, s, settings.RetentionAuditMonths); got != previous {
		t.Errorf("value %s, last written %s", got, previous)
	}
}
