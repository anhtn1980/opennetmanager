package authz

import (
	"context"
	"errors"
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
		{"narrow token does not inherit self scope", "GET /api/v1/system/info", narrow, false, PermissionDenied},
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
