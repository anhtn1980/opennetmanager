package app

import (
	"context"

	"github.com/anhtn1980/opennetmanager/internal/vault"
)

// The server refuses to start, and readiness fails, unless the vault master
// key loads: a regular file of mode 0400 or 0600 owned by the server's user,
// with at least 32 bytes, or ONM_MASTER_KEY in env=dev (SEC-013, CARD-M1-15).
// Whether the key matches stored entries is checked by onm-server vault verify.
func init() { RegisterStartupCheck("vault", checkVaultKey) }

func checkVaultKey(_ context.Context, d StartupDeps) error {
	key, err := vault.LoadMasterKey(d.MasterKey, d.Config.Env)
	if err != nil {
		return err
	}
	key.Destroy()
	return nil
}
