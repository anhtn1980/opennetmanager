package db

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrate"
	"github.com/anhtn1980/opennetmanager/internal/platform/db/migrations"
)

// Migrate applies the pending embedded migrations through the owner pool.
// env is "prod" (or ""), "dev" or "test"; logf may be nil.
func Migrate(ctx context.Context, owner *pgxpool.Pool, env string, logf func(string, ...any)) ([]migrate.Migration, error) {
	return migrate.Up(ctx, owner, migrations.FS, migrate.Options{Env: env, Logf: logf})
}

// Environment variables read by OwnerDSNFromEnv. They have the names and rules
// of the server configuration (CARD-M1-09).
const (
	envEnvironment  = "ONM_ENV"
	envOwnerDSN     = "ONM_DB_OWNER_DSN"
	envOwnerDSNFile = "ONM_DB_OWNER_DSN_FILE"
)

// OwnerDSNFromEnv returns the owner DSN and the environment name. The DSN comes
// from the file named by ONM_DB_OWNER_DSN_FILE; the plain value
// ONM_DB_OWNER_DSN is accepted with ONM_ENV=dev only (SEC-075). Errors never
// contain the DSN.
func OwnerDSNFromEnv(getenv func(string) string) (dsn, env string, err error) {
	env = getenv(envEnvironment)
	switch env {
	case "":
		env = "prod"
	case "prod", "dev", "test":
	default:
		return "", "", fmt.Errorf("%s must be prod, dev or test", envEnvironment)
	}
	plain, file := getenv(envOwnerDSN), getenv(envOwnerDSNFile)
	switch {
	case plain != "" && file != "":
		return "", "", fmt.Errorf("set only one of %s and %s", envOwnerDSN, envOwnerDSNFile)
	case plain != "" && env != "dev":
		return "", "", fmt.Errorf("%s is allowed with %s=dev only; use %s", envOwnerDSN, envEnvironment, envOwnerDSNFile)
	case plain != "":
		return plain, env, nil
	case file != "":
		data, err := os.ReadFile(file)
		if err != nil {
			return "", "", fmt.Errorf("%s: %w", envOwnerDSNFile, err)
		}
		if dsn = strings.TrimSpace(string(data)); dsn == "" {
			return "", "", fmt.Errorf("%s: the file is empty", envOwnerDSNFile)
		}
		return dsn, env, nil
	default:
		return "", "", fmt.Errorf("no owner DSN: set %s", envOwnerDSNFile)
	}
}
