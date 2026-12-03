package db

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/platform/config"
)

const canary = "canary-secret-7f3a"

func TestOwnerDSN(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "dsn")
	dsn := "postgres://onm_owner:" + canary + "@db.example.net/onm"
	if err := os.WriteFile(good, []byte(dsn+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		environ []string
		wantEnv string
		wantErr string
	}{
		{"file, default env", []string{"ONM_DB_OWNER_DSN_FILE=" + good}, "prod", ""},
		{"plain in dev", []string{"ONM_ENV=dev", "ONM_DB_OWNER_DSN=" + dsn}, "dev", ""},
		{"plain in prod", []string{"ONM_DB_OWNER_DSN=" + dsn}, "", "dev only"},
		{"nothing", nil, "", "no owner DSN"},
		{"DSN pasted as the file name", []string{"ONM_DB_OWNER_DSN_FILE=" + dsn}, "", "ONM_DB_OWNER_DSN_FILE"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got, env string
			cfg, err := config.LoadWith(config.Options{Environ: c.environ, Warn: io.Discard})
			if err == nil {
				got, env, err = OwnerDSN(cfg)
			}
			if c.wantErr == "" {
				if err != nil || got != dsn || env != c.wantEnv {
					t.Fatalf("env = %q, dsn matches = %t, error = %v", env, got == dsn, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("error = %v, want one containing %q", err, c.wantErr)
			}
			if strings.Contains(err.Error(), canary) {
				t.Error("the error contains the secret")
			}
		})
	}
}

// A connection that changes its role after login is refused before connecting.
func TestAppPoolRejectsRoleParameters(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	const base = "postgres://postgres:" + canary + "@db.example.net/onm"
	for _, dsn := range []string{
		base + "?role=onm_app",
		base + "?ROLE=onm_app",
		base + "?session_authorization=onm_app",
		base + "?options=-c%20role%3Donm_app",
		"host=db.example.net user=postgres password=" + canary + " options='-c role=onm_app'",
	} {
		_, err := NewAppPool(ctx, dsn)
		if !errors.Is(err, ErrPrivilegedRole) {
			t.Errorf("error = %v, want ErrPrivilegedRole", err)
		} else if strings.Contains(err.Error(), canary) {
			t.Errorf("the error contains the secret: %v", err)
		}
	}
}

func TestPoolsRejectBadDSN(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	bad := []string{
		"",
		"   ",
		"postgres://onm_app:" + canary + "@db.example.net:notaport/onm",
		"host=db.example.net password=" + canary + " sslmode=nonsense",
	}
	for _, dsn := range bad {
		for _, open := range []func() error{
			func() error { _, err := NewOwnerPool(ctx, dsn); return err },
			func() error { _, err := NewAppPool(ctx, dsn); return err },
			func() error { _, err := NewMaintPool(ctx, dsn); return err },
		} {
			err := open()
			if err == nil {
				t.Fatalf("a bad DSN is accepted")
			}
			if strings.Contains(err.Error(), canary) {
				t.Errorf("the error contains the secret: %v", err)
			}
		}
	}
}
