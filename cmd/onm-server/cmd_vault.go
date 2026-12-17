package main

import (
	"context"
	"fmt"
	"io"

	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/platform/config"
	"github.com/anhtn1980/opennetmanager/internal/platform/db"
	"github.com/anhtn1980/opennetmanager/internal/vault"
	"github.com/anhtn1980/opennetmanager/internal/vault/store"
)

// vaultStore builds the vault repository on the application pool.
var vaultStore = store.New

func init() {
	Register(Command{Name: "vault", Summary: "check that the master key decrypts every vault entry", Run: runVault})
}

func runVault(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || args[0] != "verify" {
		fmt.Fprintln(stderr, "Usage: onm-server vault verify")
		return 2
	}
	fail := func(err error) int {
		fmt.Fprintf(stderr, "onm-server vault verify: %v\n", err)
		return 1
	}
	cfg, err := config.Load()
	if err != nil {
		return fail(err)
	}
	key, err := vault.LoadMasterKey(cfg.MasterKey, cfg.Env)
	if err != nil {
		return fail(err)
	}
	defer key.Destroy()
	pool, err := db.NewAppPool(ctx, cfg.Database.App.Value.Reveal())
	if err != nil {
		return fail(err)
	}
	defer pool.Close()
	return verifyVault(ctx, vaultStore(pool), audit.NewWriter(pool), key, stdout, stderr)
}

func verifyVault(ctx context.Context, repo vault.Repository, sink vault.AuditSink, key *vault.Key, stdout, stderr io.Writer) int {
	svc, err := vault.New(vault.Options{Repository: repo, Audit: sink, Key: key})
	if err != nil {
		fmt.Fprintf(stderr, "onm-server vault verify: %v\n", err)
		return 1
	}
	rep, err := svc.Verify(ctx, vault.Reason{ActorType: "system", CorrelationID: "vault-verify"})
	if err != nil {
		fmt.Fprintf(stderr, "onm-server vault verify: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Vault entries: %d; decrypted %d; failed %d; external %d.\n", rep.Total, rep.OK, rep.Failed, rep.External)
	switch {
	case rep.Failed > 0:
		fmt.Fprintln(stderr, "onm-server vault verify: some entries do not decrypt with this master key")
		return 1
	case rep.Total == 0:
		fmt.Fprintln(stdout, "The vault is empty, so the master key could not be checked against stored data. The server writes a key-check entry when it starts.")
	case rep.Canaries == 0:
		fmt.Fprintln(stdout, "No key-check entry was found. The server writes one when it starts.")
	}
	return 0
}
