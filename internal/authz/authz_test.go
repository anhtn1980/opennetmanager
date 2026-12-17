package authz

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/anhtn1980/opennetmanager/internal/api/gen/spec"
)

func TestAuthorizationMatrix(t *testing.T) {
	table, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	viewer := &Subject{Roles: []string{"viewer"}}
	operator := &Subject{Roles: []string{"viewer", "operator"}}
	admin := &Subject{Roles: []string{"admin"}}
	adminStepUp := &Subject{Roles: []string{"admin"}, SteppedUp: true}
	narrow := &Subject{Roles: []string{"admin"}, Scopes: []string{"site.read"}, IsToken: true}
	cases := []struct {
		name, route string
		subject     *Subject
		export      bool
		want        Decision
	}{
		{"unknown route", "GET /absent", admin, false, NotFound},
		{"public", "GET /health", nil, false, Allow},
		{"private", "GET /api/v1/system/info", nil, false, Unauthenticated},
		{"self without additional role", "GET /api/v1/system/info", &Subject{}, false, Allow},
		{"viewer can read", "GET /api/v1/sites", viewer, false, Allow},
		{"viewer cannot manage", "GET /api/v1/settings", viewer, false, PermissionDenied},
		{"union grants operator permissions", "GET /api/v1/settings", operator, false, Allow},
		{"operator cannot manage users", "GET /api/v1/users", operator, false, PermissionDenied},
		{"admin manages users", "GET /api/v1/users", admin, false, Allow},
		{"viewer export default", "GET /api/v1/exports/{dataset}", viewer, false, PermissionDenied},
		{"viewer export opt-in", "GET /api/v1/exports/{dataset}", viewer, true, Allow},
		{"narrow token reads sites", "GET /api/v1/sites", narrow, false, Allow},
		{"narrow token cannot manage users", "GET /api/v1/users", narrow, false, PermissionDenied},
		{"narrow token has implied self", "GET /api/v1/system/info", narrow, false, Allow},
		{"admin must step up", "POST /api/v1/users", admin, false, StepUpRequired},
		{"stepped-up admin can create users", "POST /api/v1/users", adminStepUp, false, Allow},
		{"token cannot step up", "POST /api/v1/users", &Subject{Roles: []string{"admin"}, Scopes: []string{"user.manage"}, IsToken: true, SteppedUp: true}, false, StepUpNotAvailable},
		{"permission denial precedes step-up", "POST /api/v1/users", viewer, false, PermissionDenied},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := table.Check(t.Context(), tc.route, tc.subject, func(context.Context) (bool, error) { return tc.export, nil })
			if err != nil || got != tc.want {
				t.Fatalf("Check returned %q, %v, want %q", got, err, tc.want)
			}
		})
	}
}

func TestAuthorizationRejectsMalformedSpec(t *testing.T) {
	for _, key := range []string{permissionExtension, stepUpExtension} {
		t.Run(key, func(t *testing.T) {
			doc, err := spec.Load()
			if err != nil {
				t.Fatal(err)
			}
			delete(doc.Paths.Find("/health").Get.Extensions, key)
			if _, err := fromSpec(doc); err == nil {
				t.Fatal("accepted missing metadata")
			}
		})
	}
}

func TestAuthorizationPreservesExportSettingError(t *testing.T) {
	table, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	want := errors.New("test read failure")
	got, err := table.Check(t.Context(), "GET /api/v1/exports/{dataset}", &Subject{Roles: []string{"viewer"}}, func(context.Context) (bool, error) { return false, want })
	if got != PermissionDenied || !errors.Is(err, want) {
		t.Fatalf("Check returned %q, %v", got, err)
	}
}

func TestEffectivePermissions(t *testing.T) {
	table, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	subjects := map[string]Subject{
		"viewer":       {Roles: []string{"viewer"}},
		"operator":     {Roles: []string{"viewer", "operator"}},
		"admin":        {Roles: []string{"admin"}},
		"no role":      {},
		"narrow token": {Roles: []string{"admin"}, Scopes: []string{"site.read"}, IsToken: true},
	}
	for name, subject := range subjects {
		for _, export := range []bool{false, true} {
			setting := func(context.Context) (bool, error) { return export, nil }
			got, err := table.EffectivePermissions(t.Context(), subject, setting)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.IsSorted(got) || slices.Contains(got, "public") {
				t.Fatalf("%s: unsorted or public in %v", name, got)
			}
			// Every route agrees with the advertised set: a route is denied
			// exactly when its permission is not advertised.
			for pattern, r := range table.routes {
				if r.permission == "public" {
					continue
				}
				s := subject
				s.SteppedUp = true
				decision, err := table.Check(t.Context(), pattern, &s, setting)
				if err != nil {
					t.Fatal(err)
				}
				denied := decision == PermissionDenied
				if denied == slices.Contains(got, r.permission) {
					t.Fatalf("%s export=%t: %s (%s) is %q but advertised set is %v", name, export, pattern, r.permission, decision, got)
				}
			}
		}
	}
	narrow, err := table.EffectivePermissions(t.Context(), subjects["narrow token"], func(context.Context) (bool, error) { return true, nil })
	if err != nil || !slices.Equal(narrow, []string{"self", "site.read"}) {
		t.Fatalf("narrow token = %v, %v", narrow, err)
	}
	viewer, err := table.EffectivePermissions(t.Context(), subjects["viewer"], func(context.Context) (bool, error) { return false, nil })
	if err != nil || slices.Contains(viewer, "export") || slices.Contains(viewer, "user.manage") || !slices.Contains(viewer, "stream.subscribe") {
		t.Fatalf("viewer = %v, %v", viewer, err)
	}
	want := errors.New("test read failure")
	if _, err := table.EffectivePermissions(t.Context(), subjects["viewer"], func(context.Context) (bool, error) { return false, want }); !errors.Is(err, want) {
		t.Fatalf("setting error = %v", err)
	}
}
