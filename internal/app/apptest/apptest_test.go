package apptest

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/app"
)

func pass(app.Deps) (app.Middleware, error) {
	return func(next http.Handler) http.Handler { return next }, nil
}

func TestNewRefusesMissingAuthorization(t *testing.T) {
	r := new(app.Registry)
	r.RegisterMiddleware(app.Authenticate, "test-authentication", pass)
	_, err := app.New(t.Context(), app.Deps{}, app.Options{Registry: r})
	if err == nil || !strings.Contains(err.Error(), "authorization middleware missing") {
		t.Fatalf("got %v", err)
	}
}

func TestNewRefusesBadDB(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	badDSN := "postgres://test@" + addr + "/test"
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	r := Registry(pass, pass)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a, err := app.New(ctx, app.Deps{Config: Config(t, badDSN, badDSN, badDSN), Logger: logger}, app.Options{Registry: r})
	if a != nil {
		a.Close()
		t.Fatal("opened application without database")
	}
	if err == nil || !strings.Contains(err.Error(), "owner pool: connect") {
		t.Fatalf("got %v", err)
	}
}

func TestDuplicateHandlerGroup(t *testing.T) {
	r := new(app.Registry)
	mount := func(app.Mux, app.Deps) {}
	r.RegisterHandlers("sites", mount)
	defer func() {
		if recover() == nil {
			t.Error("duplicate group accepted")
		}
	}()
	r.RegisterHandlers("sites", mount)
}
