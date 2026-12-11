package apptest

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/app"
	"github.com/anhtn1980/opennetmanager/internal/platform/config"
)

func Registry(authenticate, authorize func(http.Handler) http.Handler) *app.Registry {
	r := new(app.Registry)
	r.RegisterMiddleware(app.Authenticate, "test-authentication", authenticate)
	r.RegisterMiddleware(app.Authorize, "test-authorization", authorize)
	return r
}

// Config builds the application configuration with temporary storage and
// ephemeral listeners. Use DSNs from a disposable test database.
func Config(t testing.TB, ownerDSN, appDSN, maintDSN string) *config.Config {
	t.Helper()
	return &config.Config{
		Env:     config.EnvTest,
		DataDir: t.TempDir(),
		Listen:  config.Listen{HTTPS: "127.0.0.1:0", Management: "127.0.0.1:0"},
		HTTP:    config.HTTP{ShutdownTimeout: 3 * time.Second},
		Database: config.Database{
			Owner: config.DSN{Value: config.NewSecret(ownerDSN)},
			App:   config.DSN{Value: config.NewSecret(appDSN)},
			Maint: config.DSN{Value: config.NewSecret(maintDSN)},
		},
		Session: config.Session{IdleTimeout: 45 * time.Minute, AbsoluteTimeout: 8 * time.Hour},
		TLS:     config.TLS{Hosts: []string{"localhost"}},
	}
}

// Open builds the production app with an isolated registry and clock and
// closes its pools when the test ends.
func Open(t testing.TB, ctx context.Context, cfg *config.Config, r *app.Registry, now func() time.Time) *app.Application {
	t.Helper()
	a, err := app.New(ctx, app.Deps{Config: cfg, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}, app.Options{Registry: r, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	return a
}
