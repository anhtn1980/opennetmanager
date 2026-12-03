package db

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const canary = "canary-secret-7f3a"

func TestOwnerDSNFromEnv(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "dsn")
	empty := filepath.Join(dir, "empty")
	dsn := "postgres://onm_owner:" + canary + "@db.example.net/onm"
	if err := os.WriteFile(good, []byte(dsn+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(empty, []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		env     map[string]string
		wantEnv string
		wantErr string
	}{
		{"file, default env", map[string]string{"ONM_DB_OWNER_DSN_FILE": good}, "prod", ""},
		{"plain in dev", map[string]string{"ONM_ENV": "dev", "ONM_DB_OWNER_DSN": dsn}, "dev", ""},
		{"plain in prod", map[string]string{"ONM_DB_OWNER_DSN": dsn}, "", "dev only"},
		{"plain in test", map[string]string{"ONM_ENV": "test", "ONM_DB_OWNER_DSN": dsn}, "", "dev only"},
		{"both", map[string]string{"ONM_ENV": "dev", "ONM_DB_OWNER_DSN": dsn, "ONM_DB_OWNER_DSN_FILE": good}, "", "only one"},
		{"nothing", map[string]string{}, "", "no owner DSN"},
		{"missing file", map[string]string{"ONM_DB_OWNER_DSN_FILE": filepath.Join(dir, "absent")}, "", "ONM_DB_OWNER_DSN_FILE"},
		{"empty file", map[string]string{"ONM_DB_OWNER_DSN_FILE": empty}, "", "empty"},
		{"unknown env", map[string]string{"ONM_ENV": "staging", "ONM_DB_OWNER_DSN_FILE": good}, "", "ONM_ENV"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, env, err := OwnerDSNFromEnv(func(k string) string { return c.env[k] })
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
