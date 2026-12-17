//go:build integration

package sites_test

import (
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/google/uuid"
)

const siteOne = "00000000-0000-7000-8000-000000000001"

type page[T any] struct {
	Items []T `json:"items"`
	Page  struct {
		NextCursor *string `json:"next_cursor"`
	} `json:"page"`
}

type site struct {
	ID       uuid.UUID `json:"id"`
	Slug     string    `json:"slug"`
	Name     string    `json:"name"`
	Timezone string    `json:"timezone"`
	Address  *string   `json:"address"`
}

type location struct {
	ID       uuid.UUID  `json:"id"`
	SiteID   uuid.UUID  `json:"site_id"`
	ParentID *uuid.UUID `json:"parent_id"`
	Name     string     `json:"name"`
	Kind     string     `json:"kind"`
	Path     string     `json:"path"`
}

// TestSitesVertical covers CARD-M1-38 for sites: the single-site guard, entity
// tags checked by every update and delete, step-up before a site is deleted
// and the audit record of every write (SEC-040).
func TestSitesVertical(t *testing.T) {
	c, db, u := setup(t)
	viewer := login(t, c, "val", valSecret)
	operator := login(t, c, "op", opSecret)
	admin := login(t, c, "boss", bossSecret)
	one := "/api/v1/sites/" + siteOne

	w := c.do(call{method: http.MethodGet, path: "/api/v1/sites", cookie: viewer})
	expect(t, w, http.StatusOK, "")
	if p := decode[page[site]](t, w); len(p.Items) != 1 || p.Items[0].ID.String() != siteOne {
		t.Fatalf("sites %s", w.Body)
	}
	w = c.do(call{method: http.MethodGet, path: one, cookie: viewer})
	expect(t, w, http.StatusOK, "")
	etag := w.Header().Get("ETag")
	if etag == "" || etag[0] != '"' {
		t.Fatalf("etag %q", etag)
	}

	// Single-site guard (OQ-14) and permissions.
	create := `{"slug":"branch","name":"Branch office"}`
	expect(t, c.do(call{method: http.MethodPost, path: "/api/v1/sites", body: create, cookie: operator}), http.StatusForbidden, "permission-denied")
	expect(t, c.do(call{method: http.MethodPost, path: "/api/v1/sites", body: create, cookie: admin}), http.StatusConflict, "conflict")

	// #76 finding 8: an update checks If-Match against the current version.
	patch := func(ifMatch, body string) call {
		return call{method: http.MethodPatch, path: one, body: body, cookie: admin, ifMatch: ifMatch}
	}
	expect(t, c.do(patch("", `{"name":"Head office"}`)), http.StatusPreconditionRequired, "")
	expect(t, c.do(patch(`"v1"`, `{"name":"Head office"}`)), http.StatusPreconditionFailed, "precondition-failed")
	expect(t, c.do(patch("W/"+etag, `{"name":"Head office"}`)), http.StatusPreconditionFailed, "precondition-failed")
	w = c.do(patch(etag, `{"name":"Head office","address":"1 Main St","timezone":"Asia/Ho_Chi_Minh"}`))
	expect(t, w, http.StatusOK, "")
	s := decode[site](t, w)
	if s.Name != "Head office" || s.Address == nil || *s.Address != "1 Main St" || s.Timezone != "Asia/Ho_Chi_Minh" {
		t.Fatalf("updated %s", w.Body)
	}
	newTag := w.Header().Get("ETag")
	if newTag == etag {
		t.Fatal("etag did not change")
	}
	expect(t, c.do(patch(etag, `{"name":"Stale"}`)), http.StatusPreconditionFailed, "precondition-failed")
	w = c.do(patch(newTag, `{"address":null}`))
	expect(t, w, http.StatusOK, "")
	if decode[site](t, w).Address != nil {
		t.Fatalf("address not cleared: %s", w.Body)
	}
	siteTag := w.Header().Get("ETag")
	expect(t, c.do(patch(siteTag, `{"timezone":"Mars/Base"}`)), http.StatusUnprocessableEntity, "validation-failed")

	// Locations: tree, computed path, parent in the same site.
	newLoc := func(body string) location {
		t.Helper()
		w := c.do(call{method: http.MethodPost, path: "/api/v1/locations", body: body, cookie: operator})
		if w.Code == http.StatusForbidden {
			w = c.do(call{method: http.MethodPost, path: "/api/v1/locations", body: body, cookie: admin})
		}
		expect(t, w, http.StatusCreated, "")
		l := decode[location](t, w)
		if w.Header().Get("Location") != "/api/v1/locations/"+l.ID.String() || w.Header().Get("ETag") == "" {
			t.Fatalf("headers %v", w.Header())
		}
		return l
	}
	hq := newLoc(`{"site_id":"` + siteOne + `","name":"HQ","kind":"building","parent_id":null}`)
	floor := newLoc(`{"site_id":"` + siteOne + `","name":"Floor 2","kind":"floor","parent_id":"` + hq.ID.String() + `"}`)
	rack := newLoc(`{"site_id":"` + siteOne + `","name":"Rack A","kind":"rack","parent_id":"` + floor.ID.String() + `"}`)
	if rack.Path != "HQ / Floor 2 / Rack A" || rack.SiteID.String() != siteOne {
		t.Fatalf("rack %+v", rack)
	}
	expect(t, c.do(call{method: http.MethodPost, path: "/api/v1/locations", cookie: admin,
		body: `{"site_id":"` + siteOne + `","name":"X","kind":"room","parent_id":"` + uuid.NewString() + `"}`}), http.StatusUnprocessableEntity, "validation-failed")
	expect(t, c.do(call{method: http.MethodPost, path: "/api/v1/locations", cookie: admin,
		body: `{"site_id":"` + uuid.NewString() + `","name":"X","kind":"room","parent_id":null}`}), http.StatusUnprocessableEntity, "validation-failed")
	expect(t, c.do(call{method: http.MethodPost, path: "/api/v1/locations", cookie: admin,
		body: `{"site_id":"` + siteOne + `","name":"Floor 2","kind":"floor","parent_id":"` + hq.ID.String() + `"}`}), http.StatusConflict, "conflict")

	// List, filter and page.
	var names []string
	path := "/api/v1/locations?limit=2&site_id=" + siteOne
	for range 5 {
		w := c.do(call{method: http.MethodGet, path: path, cookie: viewer})
		expect(t, w, http.StatusOK, "")
		p := decode[page[location]](t, w)
		for _, l := range p.Items {
			names = append(names, l.Name)
		}
		if p.Page.NextCursor == nil {
			break
		}
		path = "/api/v1/locations?limit=2&site_id=" + siteOne + "&cursor=" + url.QueryEscape(*p.Page.NextCursor)
	}
	if !slices.Equal(names, []string{"Floor 2", "HQ", "Rack A"}) {
		t.Fatalf("locations %v", names)
	}
	w = c.do(call{method: http.MethodGet, path: "/api/v1/locations?kind=rack", cookie: viewer})
	if p := decode[page[location]](t, w); len(p.Items) != 1 || p.Items[0].ID != rack.ID {
		t.Fatalf("kind filter %s", w.Body)
	}

	// Location update: If-Match, rename changes the path below, cycles refused.
	locURL := func(l location) string { return "/api/v1/locations/" + l.ID.String() }
	tagOf := func(l location) string {
		w := c.do(call{method: http.MethodGet, path: locURL(l), cookie: viewer})
		expect(t, w, http.StatusOK, "")
		return w.Header().Get("ETag")
	}
	expect(t, c.do(call{method: http.MethodPatch, path: locURL(hq), body: `{"name":"Main"}`, cookie: admin}), http.StatusPreconditionRequired, "")
	expect(t, c.do(call{method: http.MethodPatch, path: locURL(hq), body: `{"name":"Main"}`, cookie: admin, ifMatch: `"v1"`}),
		http.StatusPreconditionFailed, "precondition-failed")
	rackTag := tagOf(rack)
	expect(t, c.do(call{method: http.MethodPatch, path: locURL(hq), body: `{"name":"Main"}`, cookie: admin, ifMatch: tagOf(hq)}), http.StatusOK, "")
	w = c.do(call{method: http.MethodGet, path: locURL(rack), cookie: viewer})
	if decode[location](t, w).Path != "Main / Floor 2 / Rack A" || w.Header().Get("ETag") == rackTag {
		t.Fatalf("rack after rename %s (%s)", w.Body, w.Header().Get("ETag"))
	}
	expect(t, c.do(call{method: http.MethodPatch, path: locURL(hq), body: `{"parent_id":"` + rack.ID.String() + `"}`, cookie: admin,
		ifMatch: tagOf(hq)}), http.StatusUnprocessableEntity, "validation-failed")
	w = c.do(call{method: http.MethodPatch, path: locURL(rack), body: `{"parent_id":null}`, cookie: admin, ifMatch: tagOf(rack)})
	expect(t, w, http.StatusOK, "")
	if l := decode[location](t, w); l.ParentID != nil || l.Path != "Rack A" {
		t.Fatalf("moved rack %s", w.Body)
	}

	// Location delete: If-Match, no children.
	expect(t, c.do(call{method: http.MethodDelete, path: locURL(hq), cookie: admin, ifMatch: tagOf(hq)}), http.StatusConflict, "conflict")
	expect(t, c.do(call{method: http.MethodDelete, path: locURL(floor), cookie: admin}), http.StatusPreconditionRequired, "")
	expect(t, c.do(call{method: http.MethodDelete, path: locURL(floor), cookie: admin, ifMatch: `"v1"`}), http.StatusPreconditionFailed, "precondition-failed")
	expect(t, c.do(call{method: http.MethodDelete, path: locURL(floor), cookie: admin, ifMatch: tagOf(floor)}), http.StatusNoContent, "")
	expect(t, c.do(call{method: http.MethodGet, path: locURL(floor), cookie: viewer}), http.StatusNotFound, "not-found")

	// Site delete: step-up first, then If-Match; site 1 has the built-in
	// collector and locations, so it stays.
	expect(t, c.do(call{method: http.MethodDelete, path: one, cookie: admin, ifMatch: siteTag}), http.StatusForbidden, "step-up-required")
	stepUp(t, c, admin, bossSecret)
	expect(t, c.do(call{method: http.MethodDelete, path: one, cookie: admin}), http.StatusPreconditionRequired, "")
	expect(t, c.do(call{method: http.MethodDelete, path: one, cookie: admin, ifMatch: `"v1"`}), http.StatusPreconditionFailed, "precondition-failed")
	expect(t, c.do(call{method: http.MethodDelete, path: one, cookie: admin, ifMatch: siteTag}), http.StatusConflict, "conflict")

	// A second site, once the guard sees none active, can be created and
	// deleted with its audit trail.
	ctx := t.Context()
	if _, err := db.Owner.Exec(ctx, `UPDATE onm.site SET deleted_at = now() WHERE id = $1`, siteOne); err != nil {
		t.Fatal(err)
	}
	w = c.do(call{method: http.MethodPost, path: "/api/v1/sites", body: create, cookie: admin})
	expect(t, w, http.StatusCreated, "")
	branch := decode[site](t, w)
	if w.Header().Get("Location") != "/api/v1/sites/"+branch.ID.String() || branch.Timezone != "UTC" {
		t.Fatalf("created %s %v", w.Body, w.Header())
	}
	expect(t, c.do(call{method: http.MethodPost, path: "/api/v1/sites", body: `{"slug":"other","name":"Other"}`, cookie: admin}), http.StatusConflict, "conflict")
	expect(t, c.do(call{method: http.MethodDelete, path: "/api/v1/sites/" + branch.ID.String(), cookie: admin, ifMatch: w.Header().Get("ETag")}),
		http.StatusNoContent, "")

	// SEC-040: every accepted write is audited with its actor; refusals are not.
	want := map[uuid.UUID][]string{
		uuid.MustParse(siteOne): {"site.updated", "site.updated"},
		hq.ID:                   {"location.created", "location.updated"},
		floor.ID:                {"location.created", "location.deleted"},
		rack.ID:                 {"location.created", "location.updated"},
		branch.ID:               {"site.created", "site.deleted"},
	}
	for id, actions := range want {
		if got := auditActions(t, db, id); !slices.Equal(got, actions) {
			t.Errorf("audit of %s: %v, want %v", id, got, actions)
		}
	}
	var actor uuid.UUID
	if err := db.Owner.QueryRow(ctx, `SELECT actor_id FROM onm.audit_record WHERE target_id = $1 AND action = 'site.created'`, branch.ID).Scan(&actor); err != nil || actor != u.boss {
		t.Errorf("actor %v (%v)", actor, err)
	}
}
