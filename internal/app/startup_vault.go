package app

import (
	"context"

	"github.com/anhtn1980/opennetmanager/internal/vault"
	"github.com/anhtn1980/opennetmanager/internal/vault/store"
)

// The server refuses to start, and readiness fails, unless the vault master
// key loads: a regular file of mode 0400 or 0600 owned by the server's user,
// with at least 32 bytes, or ONM_MASTER_KEY in env=dev (SEC-013, CARD-M1-15).
// Whether the key matches stored entries is checked by onm-server vault verify.
// While the vault has no key-check entry, the check writes one, so that verify
// has something to check even before any other secret exists (OQ-M1-09).
func init() { RegisterStartupCheck("vault", checkVaultKey) }

func checkVaultKey(ctx context.Context, d StartupDeps) error {
	key, err := vault.LoadMasterKey(d.MasterKey, d.Config.Env)
	if err != nil {
		return err
	}
	defer key.Destroy()
	if d.App == nil || d.Audit == nil {
		return nil
	}
	return ensureVaultCanary(ctx, store.New(d.App), d.Audit, key)
}

// canaryStore is the part of the vault store that ensureVaultCanary needs.
type canaryStore interface {
	vault.Repository
	HasPurpose(context.Context, vault.Purpose) (bool, error)
}

func ensureVaultCanary(ctx context.Context, repo canaryStore, sink vault.AuditSink, key *vault.Key) error {
	found, err := repo.HasPurpose(ctx, vault.PurposeSystemCanary)
	if err != nil || found {
		return err
	}
	svc, err := vault.New(vault.Options{Repository: repo, Audit: sink, Key: key})
	if err != nil {
		return err
	}
	_, err = svc.StoreCanary(ctx)
	return err
}
