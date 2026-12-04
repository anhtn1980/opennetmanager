//go:build integration

package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/anhtn1980/opennetmanager/internal/collector"
	"github.com/anhtn1980/opennetmanager/internal/collector/store"
	"github.com/anhtn1980/opennetmanager/internal/inventory"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
)

func testContext(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	return ctx
}

func TestBuiltinCollector(t *testing.T) {
	ctx, d := testContext(t), testdb.New(t)
	s := store.New(d.App)
	c, err := s.Get(ctx, collector.BuiltinID)
	if err != nil {
		t.Fatal(err)
	}
	if c.Num != collector.BuiltinNum || c.SiteID != inventory.DefaultSiteID || c.Kind != collector.KindBuiltin ||
		c.Status != collector.StatusOffline || c.Name != "built-in" || c.LastSeenAt != nil {
		t.Errorf("built-in collector = %+v", c)
	}
	list, err := s.List(ctx, inventory.DefaultSiteID)
	if err != nil || len(list) != 1 || list[0].ID != collector.BuiltinID {
		t.Errorf("list = %+v, %v", list, err)
	}
	if _, err := s.Get(ctx, uuid.New()); !errors.Is(err, collector.ErrNotFound) {
		t.Errorf("unknown collector: error = %v", err)
	}
	for site, want := range map[uuid.UUID]bool{inventory.DefaultSiteID: true, uuid.New(): false} {
		err := pgx.BeginFunc(ctx, d.App, func(tx pgx.Tx) error {
			used, err := store.SiteInUse(ctx, tx, site)
			if used != want {
				t.Errorf("site %s in use = %t, want %t", site, used, want)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// The database numbers collectors: a number is neither chosen nor used again.
func TestNumbersAreNeverReused(t *testing.T) {
	ctx, d := testContext(t), testdb.New(t)
	const insert = `INSERT INTO onm.collector (id, site_id, name, kind, status)
		VALUES (onm.uuid_v7(), $1, $2, 'remote', 'pending') RETURNING num`
	add := func(name string) (num int16) {
		t.Helper()
		if err := d.App.QueryRow(ctx, insert, inventory.DefaultSiteID, name).Scan(&num); err != nil {
			t.Fatal(err)
		}
		return num
	}
	if n := add("one"); n != 2 {
		t.Errorf("first remote collector has number %d, want 2", n)
	}
	if _, err := d.App.Exec(ctx, "DELETE FROM onm.collector WHERE name = 'one'"); err != nil {
		t.Fatal(err)
	}
	if n := add("two"); n != 3 {
		t.Errorf("number %d after a delete, want 3", n)
	}
	for _, sql := range []string{
		"INSERT INTO onm.collector (id, num, site_id, name, kind, status) SELECT onm.uuid_v7(), 9, site_id, 'x', kind, status FROM onm.collector LIMIT 1",
		"UPDATE onm.collector SET num = 9 WHERE name = 'two'",
	} {
		if _, err := d.App.Exec(ctx, sql); err == nil {
			t.Errorf("accepted: %s", sql)
		}
	}
}
