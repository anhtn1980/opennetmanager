//go:build integration

package apptest

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/app"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
	"github.com/anhtn1980/opennetmanager/internal/platform/settings"
)

func TestComposition(t *testing.T) {
	db := testdb.New(t)
	var order []string
	record := func(name string) app.MiddlewareFactory {
		return func(d app.Deps) (app.Middleware, error) {
			if d.Settings == nil || d.App == nil {
				return nil, errors.New("missing middleware dependencies")
			}
			return func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					order = append(order, name)
					if name == "authn" && r.Header.Get("Authorization") == "Bearer test" {
						r = r.WithContext(app.WithBearerAuthentication(r.Context()))
					}
					next.ServeHTTP(w, r)
				})
			}, nil
		}
	}
	r := Registry(record("authn"), record("authz"))
	replay := false
	r.RegisterMiddleware(app.Idempotency, "idempotency", func(app.Deps) (app.Middleware, error) {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				order = append(order, "idempotency")
				if replay {
					w.WriteHeader(http.StatusNoContent)
					return
				}
				next.ServeHTTP(w, r)
			})
		}, nil
	})
	r.RegisterMiddleware(app.ETag, "etag", record("etag"))
	r.RegisterMiddleware(app.Audit, "audit", func(app.Deps) (app.Middleware, error) {
		return func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				next.ServeHTTP(w, r)
				order = append(order, "audit")
			})
		}, nil
	})
	r.RegisterHandlers("system", func(mux app.Mux, d app.Deps) {
		mux.HandleFunc("GET /api/v1/system/info", func(w http.ResponseWriter, r *http.Request) {
			order = append(order, "handler")
			op, ok := app.RequestOperation(r)
			if !ok || op.Permission != "self" {
				t.Errorf("route operation is %+v", op)
			}
			if d.Config.Database.Owner.Value.IsSet() || d.Config.Database.Maint.Value.IsSet() || d.Config.MasterKey.EnvValue.IsSet() {
				t.Error("handler received privileged configuration")
			}
			idle, err := settings.Value[int](r.Context(), d.Settings, settings.AuthSessionIdleMinutes)
			if err != nil || idle != 45 {
				t.Errorf("idle fallback = %d, %v", idle, err)
			}
			w.WriteHeader(http.StatusNoContent)
		})
	})
	var unready bool
	r.RegisterStartupCheck("test", func(context.Context, app.StartupDeps) error {
		if unready {
			return errors.New("test check unavailable")
		}
		return nil
	})
	started := make(chan struct{})
	stopped := make(chan struct{})
	r.RegisterBackground("test", func(context.Context, app.BackgroundDeps) error { close(started); return nil },
		func(context.Context, app.BackgroundDeps) error { close(stopped); return nil })
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cfg := Config(t, db.OwnerDSN, db.AppDSN, db.MaintDSN)
	a := Open(t, ctx, cfg, r, time.Now)
	request := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}
	w := request("/api/v1/system/info")
	want := []string{"authn", "authz", "idempotency", "etag", "handler", "audit"}
	if w.Code != 204 || !slices.Equal(order, want) {
		t.Fatalf("status %d, chain %v, body %s", w.Code, order, w.Body)
	}
	if w.Header().Get("X-Correlation-ID") == "" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("transport headers missing: %v", w.Header())
	}
	for _, hit := range []bool{true, false} {
		replay = hit
		order = nil
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/auth/me", strings.NewReader(`{"email":null}`))
		req.Header.Set("Content-Type", "application/merge-patch+json")
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		want := http.StatusPreconditionRequired
		if hit {
			want = http.StatusNoContent
		}
		if w.Code != want || !slices.Contains(order, "idempotency") {
			t.Fatalf("replay %t: status %d, order %v, body %s", hit, w.Code, order, w.Body)
		}
	}
	for _, bearer := range []bool{true, false} {
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/auth/me", strings.NewReader(`{"email":null}`))
		req.Header.Set("Content-Type", "application/merge-patch+json")
		req.AddCookie(&http.Cookie{Name: "__Host-onm_session", Value: "test-cookie"})
		want := http.StatusForbidden
		if bearer {
			req.Header.Set("Authorization", "Bearer test")
			want = http.StatusPreconditionRequired
		}
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("bearer %t: status %d, want %d", bearer, w.Code, want)
		}
	}
	if w := request("/ready"); w.Code != 200 {
		t.Fatalf("ready: %d %s", w.Code, w.Body)
	}
	unready = true
	if w := request("/ready"); w.Code != 503 || strings.Contains(w.Body.String(), "test check unavailable") {
		t.Fatalf("unready: %d %s", w.Code, w.Body)
	}
	if w := request("/health"); w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"status":"ok"}` {
		t.Fatalf("health: %d %s", w.Code, w.Body)
	}
	if w := request("/metrics"); strings.Contains(w.Body.String(), "# HELP ") {
		t.Fatalf("public metrics: %d", w.Code)
	}
	if w := request("/api/v1/settings"); w.Code != 501 {
		t.Fatalf("stub: %d %s", w.Code, w.Body)
	}

	listenCtx, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- a.Run(listenCtx) }()
	select {
	case <-started:
	case err := <-done:
		t.Fatalf("server start: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case <-stopped:
	default:
		t.Fatal("shutdown did not stop hook")
	}
}

func TestRouteWithoutPermission(t *testing.T) {
	testRejectedMount(t, func(mux app.Mux, _ app.Deps) {
		mux.HandleFunc("GET /api/v1/private", func(http.ResponseWriter, *http.Request) {})
	}, "outside the registered OpenAPI group")
}

func TestMountCollision(t *testing.T) {
	testRejectedMount(t, func(mux app.Mux, _ app.Deps) {
		handler := func(http.ResponseWriter, *http.Request) {}
		mux.HandleFunc("GET /api/v1/system/info", handler)
		mux.HandleFunc("GET /api/v1/system/info", handler)
	}, "conflicts with pattern")
}

func testRejectedMount(t *testing.T, mount func(app.Mux, app.Deps), want string) {
	t.Helper()
	db := testdb.New(t)
	r := Registry(pass, pass)
	r.RegisterHandlers("system", mount)
	cfg := Config(t, db.OwnerDSN, db.AppDSN, db.MaintDSN)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a, err := app.New(t.Context(), app.Deps{Config: cfg, Logger: logger}, app.Options{Registry: r})
	if a != nil {
		a.Close()
		t.Fatal("conflicting mount accepted")
	}
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("got %v", err)
	}
}
