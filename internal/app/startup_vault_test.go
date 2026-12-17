package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/platform/config"
	"github.com/anhtn1980/opennetmanager/internal/vault"
)

func TestVaultStartupCheck(t *testing.T) {
	if _, ok := defaults.checks["vault"]; !ok {
		t.Fatal("the vault check is not registered with the default registry")
	}
	dir := t.TempDir()
	good := filepath.Join(dir, "master.key")
	if err := os.WriteFile(good, bytes.Repeat([]byte{5}, 32), 0o400); err != nil {
		t.Fatal(err)
	}
	open := filepath.Join(dir, "open.key")
	if err := os.WriteFile(open, bytes.Repeat([]byte{5}, 32), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(open, 0o644); err != nil {
		t.Fatal(err)
	}
	deps := func(mk config.MasterKey) StartupDeps {
		return StartupDeps{Deps: Deps{Config: &config.Config{Env: config.EnvProd}}, MasterKey: mk}
	}
	if err := checkVaultKey(context.Background(), deps(config.MasterKey{File: good})); err != nil {
		t.Errorf("valid key file refused: %v", err)
	}
	for name, mk := range map[string]config.MasterKey{
		"none":        {},
		"missing":     {File: filepath.Join(dir, "none")},
		"world read":  {File: open},
		"env in prod": {EnvValue: config.NewSecret(string(bytes.Repeat([]byte{"k"[0]}, 40)))},
	} {
		if err := checkVaultKey(context.Background(), deps(mk)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

type canaryRepo struct {
	vault.Repository
	entries []vault.Entry
}

func (c *canaryRepo) HasPurpose(_ context.Context, p vault.Purpose) (bool, error) {
	return slices.ContainsFunc(c.entries, func(e vault.Entry) bool { return e.Purpose == p }), nil
}

func (c *canaryRepo) Insert(_ context.Context, e vault.Entry) error {
	c.entries = append(c.entries, e)
	return nil
}

type discardAudit struct{}

func (discardAudit) Write(context.Context, ...audit.Record) error { return nil }

func TestVaultCanary(t *testing.T) {
	key, err := vault.DeriveKey(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	repo := &canaryRepo{}
	for range 2 {
		if err := ensureVaultCanary(context.Background(), repo, discardAudit{}, key); err != nil {
			t.Fatal(err)
		}
	}
	if len(repo.entries) != 1 || repo.entries[0].Purpose != vault.PurposeSystemCanary {
		t.Errorf("entries = %+v", repo.entries)
	}
}
