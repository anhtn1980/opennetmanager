//go:build integration

package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/testdb"
	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
	"github.com/anhtn1980/opennetmanager/internal/platform/partman"
	"github.com/anhtn1980/opennetmanager/internal/vault"
)

func TestVaultVerify(t *testing.T) {
	ctx := t.Context()
	d := testdb.New(t)
	registry, err := metrics.New()
	if err != nil {
		t.Fatal(err)
	}
	partitions, err := partman.New(d.Maint, registry)
	if err != nil {
		t.Fatal(err)
	}
	if err := audit.RegisterPartitions(partitions); err != nil {
		t.Fatal(err)
	}
	if _, err := partitions.EnsurePartitions(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	repo, sink := vaultStore(d.App), audit.NewWriter(d.App)
	key := func(b byte) *vault.Key {
		k, err := vault.DeriveKey(bytes.Repeat([]byte{b}, 32))
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	run := func(k *vault.Key) (int, string, string) {
		var out, errOut bytes.Buffer
		code := verifyVault(ctx, repo, sink, k, &out, &errOut)
		return code, out.String(), errOut.String()
	}

	code, out, _ := run(key(1))
	if code != 0 || !strings.Contains(out, "Vault entries: 0;") || !strings.Contains(out, "vault is empty") {
		t.Errorf("empty vault: %d %q", code, out)
	}
	svc, err := vault.New(vault.Options{Repository: repo, Audit: sink, Key: key(1)})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := svc.Store(ctx, vault.PurposeDeviceCredential, []byte(`{"auth_pass":"x"}`)); err != nil {
			t.Fatal(err)
		}
	}
	if code, out, _ := run(key(1)); code != 0 || !strings.Contains(out, "Vault entries: 2; decrypted 2; failed 0") ||
		!strings.Contains(out, "No key-check entry") {
		t.Errorf("matching key: %d %q", code, out)
	}
	if _, err := svc.StoreCanary(ctx); err != nil {
		t.Fatal(err)
	}
	if code, out, _ := run(key(1)); code != 0 || !strings.Contains(out, "Vault entries: 3; decrypted 3; failed 0") ||
		strings.Contains(out, "No key-check entry") {
		t.Errorf("matching key with key check: %d %q", code, out)
	}
	if code, out, errOut := run(key(2)); code != 1 || !strings.Contains(out, "failed 3") || !strings.Contains(errOut, "do not decrypt") {
		t.Errorf("other key: %d %q %q", code, out, errOut)
	}
	var n int
	if err := d.App.QueryRow(ctx, `SELECT count(*) FROM onm.audit_record WHERE action = 'vault.verify'`).Scan(&n); err != nil || n != 4 {
		t.Errorf("vault.verify records = %d, %v", n, err)
	}
}

func TestVaultUsage(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runVault(context.Background(), nil, &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "Usage") {
		t.Errorf("no arguments: %d %q", code, errOut.String())
	}
}
