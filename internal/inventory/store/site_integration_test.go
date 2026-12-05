//go:build integration

package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/anhtn1980/opennetmanager/internal/inventory"
	"github.com/anhtn1980/opennetmanager/internal/inventory/store"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrate"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrations"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
)

func testContext(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	return ctx
}

// collectorUse stands in for the SiteUse of the collector module, whose store
// this module may not import (modlint R1): it reports site #1, the site of the
// built-in collector, as in use, answering through the delete transaction. The
// real function is tested in internal/collector/store. The two are first put
// together by the composition root (CARD-M1-30), which must test the pairing.
func collectorUse(ctx context.Context, tx pgx.Tx, siteID uuid.UUID) (used bool, err error) {
	err = tx.QueryRow(ctx, "SELECT $1::uuid = $2::uuid", siteID, inventory.DefaultSiteID).Scan(&used)
	return used, err
}

// start returns a service on the application role of a fresh database.
func start(t *testing.T) (context.Context, *testdb.DB, *inventory.Service) {
	t.Helper()
	d := testdb.New(t)
	return testContext(t), d, inventory.NewService(store.New(d.App, collectorUse))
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

func wantErr(t *testing.T, what string, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Errorf("%s: error = %v, want %v", what, err, want)
	}
}

func ptr[T any](v T) *T { return &v }

func TestSiteLifecycle(t *testing.T) {
	ctx, _, s := start(t)
	site := must[inventory.Site](t)

	seed := site(s.GetSite(ctx, inventory.DefaultSiteID))
	if seed.Slug != "default" || seed.Timezone != "UTC" || string(seed.Attributes) != "{}" {
		t.Errorf("site #1 = %+v", seed)
	}
	a := site(s.CreateSite(ctx, inventory.NewSite{Slug: "branch", Name: "Branch", Address: ptr("1 Example Road")}))
	if a.ID.Version() != 7 || a.Timezone != "UTC" || string(a.Attributes) != "{}" {
		t.Errorf("created = %+v", a)
	}
	_, err := s.CreateSite(ctx, inventory.NewSite{Slug: "branch", Name: "Other"})
	wantErr(t, "duplicate slug", err, inventory.ErrSlugTaken)

	b := site(s.UpdateSite(ctx, a.ID, inventory.SiteChanges{
		Name: ptr("Branch 2"), Timezone: ptr("Asia/Ho_Chi_Minh"), SetAddress: true,
		Attributes: json.RawMessage(`{"owner":"it@example.net"}`),
	}))
	if b.Slug != "branch" || b.Name != "Branch 2" || b.Address != nil || b.Version() <= a.Version() {
		t.Errorf("updated = %+v", b)
	}
	if got := site(s.GetSite(ctx, a.ID)); got.Version() != b.Version() || !strings.Contains(string(got.Attributes), "it@example.net") {
		t.Errorf("read back = %+v", got)
	}

	stale := errors.New("stale")
	unchanged := func(current inventory.Site) error {
		if current.Version() != a.Version() {
			return stale
		}
		return nil
	}
	_, err = s.UpdateSite(ctx, a.ID, inventory.SiteChanges{Name: ptr("lost")}, unchanged)
	wantErr(t, "stale update", err, stale)
	wantErr(t, "stale delete", s.DeleteSite(ctx, a.ID, unchanged), stale)

	var invalid *inventory.ValidationError
	for _, attributes := range []string{`{"a":"\u0000"}`, `{"a":"\ud800"}`} {
		_, err = s.UpdateSite(ctx, a.ID, inventory.SiteChanges{Attributes: json.RawMessage(attributes)})
		if !errors.As(err, &invalid) || invalid.Field != "attributes" {
			t.Errorf("%s: error = %v", attributes, err)
		}
	}

	// AC-4: the slug of a deleted site is free again.
	if err := s.DeleteSite(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	_, err = s.GetSite(ctx, a.ID)
	wantErr(t, "get deleted", err, inventory.ErrNotFound)
	_, err = s.UpdateSite(ctx, a.ID, inventory.SiteChanges{Name: ptr("x")})
	wantErr(t, "update deleted", err, inventory.ErrNotFound)
	wantErr(t, "delete twice", s.DeleteSite(ctx, a.ID), inventory.ErrNotFound)
	site(s.CreateSite(ctx, inventory.NewSite{Slug: "branch", Name: "Branch"}))

	// The built-in collector belongs to site #1.
	wantErr(t, "delete site #1", s.DeleteSite(ctx, inventory.DefaultSiteID), inventory.ErrSiteInUse)
}

func TestConcurrentSiteWrites(t *testing.T) {
	ctx, _, s := start(t)
	full := errors.New("full")
	atMostTwo := func(active int) error {
		if active >= 2 {
			return full
		}
		return nil
	}
	race := func(write func(i int) error, refusal error) {
		t.Helper()
		errs := make([]error, 6)
		var wg sync.WaitGroup
		for i := range errs {
			wg.Go(func() { errs[i] = write(i) })
		}
		wg.Wait()
		won := 0
		for _, err := range errs {
			if err == nil {
				won++
			} else {
				wantErr(t, "loser", err, refusal)
			}
		}
		if won != 1 {
			t.Errorf("%d writes succeeded, want 1", won)
		}
	}
	race(func(i int) error {
		_, err := s.CreateSite(ctx, inventory.NewSite{Slug: "s" + string(rune('a'+i)), Name: "S"}, atMostTwo)
		return err
	}, full)

	seed := must[inventory.Site](t)(s.GetSite(ctx, inventory.DefaultSiteID))
	stale := errors.New("stale")
	race(func(int) error {
		_, err := s.UpdateSite(ctx, seed.ID, inventory.SiteChanges{Name: ptr("renamed")}, func(c inventory.Site) error {
			if c.Version() != seed.Version() {
				return stale
			}
			return nil
		})
		return err
	}, stale)
}

func TestLocationTree(t *testing.T) {
	ctx, _, s := start(t)
	loc := must[inventory.Location](t)
	main := inventory.DefaultSiteID
	create := func(site uuid.UUID, parent *uuid.UUID, name string) (inventory.Location, error) {
		return s.CreateLocation(ctx, inventory.NewLocation{SiteID: site, ParentID: parent, Name: name, Kind: inventory.KindRoom})
	}
	move := func(id uuid.UUID, parent *uuid.UUID) (inventory.Location, error) {
		return s.UpdateLocation(ctx, id, inventory.LocationChanges{SetParent: true, ParentID: parent})
	}

	hq := loc(create(main, nil, "HQ"))
	floor := loc(create(main, &hq.ID, "Floor 2"))
	rack := loc(create(main, &floor.ID, "Rack A"))
	if rack.Path != "HQ / Floor 2 / Rack A" || hq.Path != "HQ" || *rack.ParentID != floor.ID {
		t.Errorf("paths = %q, %q", hq.Path, rack.Path)
	}

	// Sibling names are unique, at the root as well.
	_, err := create(main, nil, "HQ")
	wantErr(t, "duplicate root", err, inventory.ErrNameTaken)
	_, err = create(main, &hq.ID, "Floor 2")
	wantErr(t, "duplicate child", err, inventory.ErrNameTaken)
	loc(create(main, &rack.ID, "HQ"))

	// AC-9: a location and its parent belong to the same existing site.
	other := must[inventory.Site](t)(s.CreateSite(ctx, inventory.NewSite{Slug: "other", Name: "Other"}))
	_, err = create(other.ID, &hq.ID, "stray")
	wantErr(t, "parent in another site", err, inventory.ErrInvalidParent)
	away := loc(create(other.ID, nil, "Away"))
	_, err = move(away.ID, &hq.ID)
	wantErr(t, "move across sites", err, inventory.ErrInvalidParent)
	_, err = create(main, ptr(uuid.New()), "orphan")
	wantErr(t, "unknown parent", err, inventory.ErrInvalidParent)
	_, err = create(uuid.New(), nil, "nowhere")
	wantErr(t, "unknown site", err, inventory.ErrSiteNotFound)

	_, err = move(hq.ID, &hq.ID)
	wantErr(t, "below itself", err, inventory.ErrCycle)
	_, err = move(hq.ID, &rack.ID)
	wantErr(t, "below a descendant", err, inventory.ErrCycle)

	renamed := loc(s.UpdateLocation(ctx, hq.ID, inventory.LocationChanges{Name: ptr("Head office"), Kind: ptr(inventory.KindBuilding)}))
	if renamed.Version() <= hq.Version() || renamed.Kind != inventory.KindBuilding || renamed.ParentID != nil {
		t.Errorf("renamed = %+v", renamed)
	}
	// The paths below a renamed location changed, so their versions did too.
	below := loc(s.GetLocation(ctx, rack.ID))
	if below.Version() <= rack.Version() {
		t.Errorf("version below a renamed location: %d, was %d", below.Version(), rack.Version())
	}
	loc(s.UpdateLocation(ctx, hq.ID, inventory.LocationChanges{Kind: ptr(inventory.KindOther)}))
	loc(s.UpdateLocation(ctx, hq.ID, inventory.LocationChanges{Kind: ptr(inventory.KindBuilding)}))
	if got := loc(s.GetLocation(ctx, rack.ID)); got.Version() != below.Version() {
		t.Errorf("a change of kind touched the locations below")
	}
	grandchild := must[inventory.Page[inventory.Location]](t)(s.ListLocations(ctx, inventory.LocationQuery{ParentID: &rack.ID})).Items[0]
	moved := loc(move(rack.ID, nil))
	if got := loc(s.GetLocation(ctx, grandchild.ID)); got.Path != "Rack A / HQ" || got.Version() <= grandchild.Version() {
		t.Errorf("below a moved location = %+v", got)
	}
	if moved.Path != "Rack A" || moved.ParentID != nil {
		t.Errorf("moved = %+v", moved)
	}
	if got := loc(s.GetLocation(ctx, floor.ID)); got.Path != "Head office / Floor 2" {
		t.Errorf("path after rename = %q", got.Path)
	}

	wantErr(t, "delete a parent", s.DeleteLocation(ctx, hq.ID), inventory.ErrHasChildren)
	wantErr(t, "delete a site with locations", s.DeleteSite(ctx, other.ID), inventory.ErrHasLocations)
	// AC-4 and AC-9: a deleted location frees its name and is no parent.
	for _, id := range []uuid.UUID{floor.ID, hq.ID, away.ID} {
		if err := s.DeleteLocation(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	_, err = s.GetLocation(ctx, hq.ID)
	wantErr(t, "get deleted", err, inventory.ErrNotFound)
	_, err = create(main, &hq.ID, "late")
	wantErr(t, "deleted parent", err, inventory.ErrInvalidParent)
	loc(create(main, nil, "Head office"))
	if err := s.DeleteSite(ctx, other.ID); err != nil {
		t.Fatal(err)
	}
	_, err = create(other.ID, nil, "gone")
	wantErr(t, "deleted site", err, inventory.ErrSiteNotFound)
}

// A display path may not outgrow the API, whichever write would cause it.
func TestLocationPathLimit(t *testing.T) {
	ctx, _, s := start(t)
	loc := must[inventory.Location](t)
	long := func(c string) string { return strings.Repeat(c, 120) }
	var parent *uuid.UUID
	var ids []uuid.UUID
	for _, name := range []string{"r", long("b"), long("c"), long("d"), long("e")} {
		l := loc(s.CreateLocation(ctx, inventory.NewLocation{SiteID: inventory.DefaultSiteID, ParentID: parent, Name: name, Kind: inventory.KindOther}))
		parent, ids = &l.ID, append(ids, l.ID)
	}
	var invalid *inventory.ValidationError
	_, err := s.CreateLocation(ctx, inventory.NewLocation{SiteID: inventory.DefaultSiteID, ParentID: parent, Name: long("f"), Kind: inventory.KindOther})
	if !errors.As(err, &invalid) {
		t.Errorf("deep create: error = %v", err)
	}
	// Renaming the root lengthens the path of the deepest location.
	_, err = s.UpdateLocation(ctx, ids[0], inventory.LocationChanges{Name: ptr(long("a"))})
	if !errors.As(err, &invalid) {
		t.Errorf("rename of the root: error = %v", err)
	}
	if got := loc(s.GetLocation(ctx, ids[0])); got.Name != "r" {
		t.Errorf("a refused write was kept: %q", got.Name)
	}
}

// Two moves that are each fine alone must not form a cycle together.
func TestConcurrentMovesMakeNoCycle(t *testing.T) {
	ctx, _, s := start(t)
	loc := must[inventory.Location](t)
	newRoot := func(name string) uuid.UUID {
		return loc(s.CreateLocation(ctx, inventory.NewLocation{SiteID: inventory.DefaultSiteID, Name: name, Kind: inventory.KindRoom})).ID
	}
	a, b := newRoot("a"), newRoot("b")
	for range 10 {
		var errs [2]error
		var wg sync.WaitGroup
		for i, m := range [2][2]uuid.UUID{{a, b}, {b, a}} {
			wg.Go(func() {
				_, errs[i] = s.UpdateLocation(ctx, m[0], inventory.LocationChanges{SetParent: true, ParentID: &m[1]})
			})
		}
		wg.Wait()
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatalf("errors = %v, want exactly one move", errs)
		}
		wantErr(t, "loser", errors.Join(errs[0], errs[1]), inventory.ErrCycle)
		for _, id := range []uuid.UUID{a, b} {
			loc(s.UpdateLocation(ctx, id, inventory.LocationChanges{SetParent: true}))
		}
	}
}

func TestListing(t *testing.T) {
	ctx, _, s := start(t)
	for _, slug := range []string{"c", "a", "b"} {
		must[inventory.Site](t)(s.CreateSite(ctx, inventory.NewSite{Slug: slug, Name: "Site " + strings.ToUpper(slug)}))
	}
	// walk reads a listing two entries at a time.
	walk := func(q inventory.PageQuery) (slugs []string) {
		t.Helper()
		q.Limit = 2
		for {
			p := must[inventory.Page[inventory.Site]](t)(s.ListSites(ctx, q))
			for _, x := range p.Items {
				slugs = append(slugs, x.Slug)
			}
			if q.After = p.Next; q.After == nil {
				return slugs
			}
		}
	}
	for sort, want := range map[inventory.Sort]string{
		"": "default a b c", "-name": "c b a default", "slug": "a b c default",
		"-slug": "default c b a", "created_at": "default c a b", "-created_at": "b a c default",
	} {
		if got := strings.Join(walk(inventory.PageQuery{Sort: sort}), " "); got != want {
			t.Errorf("sort %q: %s, want %s", sort, got, want)
		}
	}
	if got := walk(inventory.PageQuery{Search: "SITE "}); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("search: %v", got)
	}
	if got := walk(inventory.PageQuery{Search: "%"}); got != nil {
		t.Errorf("the search text is not a pattern: %v", got)
	}

	var parent *uuid.UUID
	for _, in := range []inventory.NewLocation{
		{Name: "Building", Kind: inventory.KindBuilding},
		{Name: "Floor", Kind: inventory.KindFloor},
		{Name: "Rack", Kind: inventory.KindRack},
	} {
		in.SiteID, in.ParentID = inventory.DefaultSiteID, parent
		l := must[inventory.Location](t)(s.CreateLocation(ctx, in))
		if parent == nil {
			parent = &l.ID
		}
	}
	names := func(q inventory.LocationQuery) (out []string) {
		t.Helper()
		for _, l := range must[inventory.Page[inventory.Location]](t)(s.ListLocations(ctx, q)).Items {
			out = append(out, l.Path)
		}
		return out
	}
	for what, tc := range map[string]struct {
		q    inventory.LocationQuery
		want []string
	}{
		"all":      {inventory.LocationQuery{}, []string{"Building", "Building / Floor", "Building / Rack"}},
		"children": {inventory.LocationQuery{ParentID: parent}, []string{"Building / Floor", "Building / Rack"}},
		"kind":     {inventory.LocationQuery{Kind: inventory.KindRack}, []string{"Building / Rack"}},
		"site":     {inventory.LocationQuery{SiteID: ptr(uuid.New())}, nil},
		"after": {inventory.LocationQuery{PageQuery: inventory.PageQuery{After: parent}, SiteID: ptr(inventory.DefaultSiteID)},
			[]string{"Building / Floor", "Building / Rack"}},
		"before": {inventory.LocationQuery{PageQuery: inventory.PageQuery{Sort: "-name", After: parent}}, nil},
	} {
		if got := names(tc.q); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q, want %q", what, got, tc.want)
		}
	}
}

// The seeds can be repeated, and 0002 can be reverted and applied again.
func TestMigration0002(t *testing.T) {
	ctx, d := testContext(t), testdb.NewEmpty(t)
	fsys := fstest.MapFS{}
	for _, name := range []string{"0001_platform_init.sql", "0002_inventory_sites.sql"} {
		data, err := migrations.FS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		fsys[name] = &fstest.MapFile{Data: data}
	}
	o := migrate.Options{Env: "test"}
	up := func() {
		t.Helper()
		if _, err := migrate.Up(ctx, d.Admin, fsys, o); err != nil {
			t.Fatal(err)
		}
	}
	up()
	if _, err := migrate.Down(ctx, d.Admin, fsys, 1, o); err != nil {
		t.Fatal(err)
	}
	up()

	sql := string(fsys["0002_inventory_sites.sql"].Data)
	from, to := strings.Index(sql, "-- Seeds"), strings.Index(sql, "-- +migrate Down")
	if from < 0 || to < from {
		t.Fatal("seed section not found")
	}
	if _, err := d.Owner.Exec(ctx, "UPDATE onm.site SET slug = 'renamed'"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Owner.Exec(ctx, sql[from:to]); err != nil {
		t.Fatal(err)
	}
	var sites, collectors int
	if err := d.Owner.QueryRow(ctx, "SELECT (SELECT count(*) FROM onm.site), (SELECT count(*) FROM onm.collector)").
		Scan(&sites, &collectors); err != nil {
		t.Fatal(err)
	}
	if sites != 1 || collectors != 1 {
		t.Errorf("%d sites and %d collectors after repeating the seeds", sites, collectors)
	}
}
