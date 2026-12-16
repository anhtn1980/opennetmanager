package authn

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/google/uuid"
)

func TestCredentialSelection(t *testing.T) {
	user := uuid.New()
	for _, tc := range []struct {
		name, permission, cookie, header string
		want                             int
		useBearer                        bool
	}{
		{"public", "public", "", "", 204, false},
		{"public with cookie", "public", CookieName + "=ignored", "", 204, false},
		{"no credential", "self", "", "", 401, false},
		{"unprefixed cookie", "self", "onm_session=valid", "", 401, false},
		{"cookie", "self", CookieName + "=valid", "", 204, false},
		{"expired cookie", "self", CookieName + "=expired", "", 401, false},
		{"bearer", "self", "", "Bearer valid", 204, true},
		{"both", "self", CookieName + "=valid", "bearer valid", 204, true},
		{"revoked bearer with valid session", "self", CookieName + "=valid", "Bearer revoked", 401, false},
		{"unsupported credential", "self", CookieName + "=valid", "Basic valid", 401, false},
		{"unknown route", "", "", "Bearer valid", 404, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			marked := false
			verify := func(bearer bool) Authenticate {
				return func(_ context.Context, secret string, _ netip.Addr) (Principal, error) {
					calls++
					if secret != "valid" {
						return Principal{}, ErrUnauthenticated
					}
					return Principal{UserID: user, IsToken: bearer}, nil
				}
			}
			options := Options{
				Permission: func(*http.Request) (string, bool) { return tc.permission, tc.permission != "" },
				Cookie:     verify(false), Bearer: verify(true),
				MarkBearer: func(ctx context.Context) context.Context { marked = true; return ctx },
				Reject: func(w http.ResponseWriter, _ *http.Request, err error) {
					if !errors.Is(err, ErrUnauthenticated) {
						t.Errorf("unexpected error: %v", err)
					}
					w.WriteHeader(http.StatusUnauthorized)
				},
			}
			req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
			req.Header.Set("Cookie", tc.cookie)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			w := httptest.NewRecorder()
			options.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				p, ok := FromContext(r.Context())
				if tc.permission == "public" {
					if ok {
						t.Error("public operation unexpectedly resolved a principal")
					}
				} else if !ok || p.UserID != user || p.IsToken != tc.useBearer {
					t.Error("principal was not set correctly")
				}
				w.WriteHeader(http.StatusNoContent)
			})).ServeHTTP(w, req)
			if w.Code != tc.want || marked != tc.useBearer {
				t.Fatalf("status %d, bearer marker %t", w.Code, marked)
			}
			if (tc.permission == "public" || tc.permission == "") && calls != 0 {
				t.Fatalf("credential verifier ran %d times", calls)
			}
		})
	}
}
