package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/platform/config"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrate"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrations"
)

// Migrate applies the pending embedded migrations through the owner pool.
// env is "prod" (or ""), "dev" or "test"; logf may be nil.
func Migrate(ctx context.Context, owner *pgxpool.Pool, env string, logf func(string, ...any)) ([]migrate.Migration, error) {
	return migrate.Up(ctx, owner, migrations.FS, migrate.Options{Env: env, Logf: logf})
}

// OwnerDSN returns the owner DSN and the environment name from a loaded server
// configuration, which applies the secret rules (SEC-075). The returned DSN is a
// plain secret: pass it to NewOwnerPool and nowhere else.
func OwnerDSN(c *config.Config) (dsn, env string, err error) {
	if !c.Database.Owner.Value.IsSet() {
		return "", "", errors.New("no owner DSN: set ONM_DB_OWNER_DSN_FILE or db.owner.dsn_file")
	}
	return c.Database.Owner.Value.Reveal(), string(c.Env), nil
}
