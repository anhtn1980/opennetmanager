package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// Values are refused before the repository is touched: it is nil here.
func TestValidationBeforeStorage(t *testing.T) {
	ctx, s := context.Background(), NewService(nil)
	long, local := strings.Repeat("a", 501), "Local"
	for name, tc := range map[string]struct {
		field  string
		change func(*NewSite)
	}{
		"upper-case slug": {"slug", func(n *NewSite) { n.Slug = "HQ" }},
		"long slug":       {"slug", func(n *NewSite) { n.Slug = strings.Repeat("a", 41) }},
		"no name":         {"name", func(n *NewSite) { n.Name = "" }},
		"long name":       {"name", func(n *NewSite) { n.Name = strings.Repeat("é", 121) }},
		"NUL in name":     {"name", func(n *NewSite) { n.Name = "a\x00" }},
		"invalid UTF-8":   {"name", func(n *NewSite) { n.Name = "\xff" }},
		"unknown zone":    {"timezone", func(n *NewSite) { n.Timezone = "Mars/Olympus" }},
		"host zone":       {"timezone", func(n *NewSite) { n.Timezone = local }},
		"long address":    {"address", func(n *NewSite) { n.Address = &long }},
		"array":           {"attributes", func(n *NewSite) { n.Attributes = json.RawMessage(`[1]`) }},
		"broken JSON":     {"attributes", func(n *NewSite) { n.Attributes = json.RawMessage(`{`) }},
	} {
		in := NewSite{Slug: "hq", Name: "HQ", Timezone: "Asia/Ho_Chi_Minh"}
		tc.change(&in)
		_, err := s.CreateSite(ctx, in)
		wantField(t, name, err, tc.field)
	}

	_, err := s.CreateLocation(ctx, NewLocation{SiteID: DefaultSiteID, Name: "x", Kind: "shed"})
	wantField(t, "kind", err, "kind")
	_, err = s.CreateLocation(ctx, NewLocation{SiteID: DefaultSiteID, Kind: KindRoom})
	wantField(t, "location name", err, "name")
	_, err = s.ListSites(ctx, PageQuery{Sort: "address"})
	wantField(t, "site sort", err, "sort")
	_, err = s.ListLocations(ctx, LocationQuery{PageQuery: PageQuery{Sort: SortSlug}})
	wantField(t, "location sort", err, "sort")
	_, err = s.ListLocations(ctx, LocationQuery{Kind: "shed"})
	wantField(t, "kind filter", err, "kind")
}

func wantField(t *testing.T, name string, err error, field string) {
	t.Helper()
	var v *ValidationError
	if !errors.As(err, &v) || v.Field != field {
		t.Errorf("%s: error = %v, want a validation error of %s", name, err, field)
	}
}

func TestPaging(t *testing.T) {
	for limit, want := range map[int]int{-1: DefaultLimit, 0: DefaultLimit, 7: 7, 1000: MaxLimit} {
		q := PageQuery{Limit: limit}
		if err := q.normalize(SortName); err != nil || q.Limit != want || q.Sort != SortName {
			t.Errorf("limit %d: %+v, %v", limit, q, err)
		}
	}
	ids := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	same := func(id uuid.UUID) uuid.UUID { return id }
	if p := page(ids, 3, same); len(p.Items) != 3 || p.Next != nil {
		t.Errorf("full last page: %+v", p)
	}
	if p := page(ids, 2, same); len(p.Items) != 2 || p.Next == nil || *p.Next != ids[1] {
		t.Errorf("page with a successor: %+v", p)
	}
}
