package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/anhtn1980/opennetmanager/internal/platform/config"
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
