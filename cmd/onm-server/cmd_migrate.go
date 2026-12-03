package main

import (
	"context"
	"fmt"
	"io"

	"github.com/anhtn1980/opennetmanager/internal/platform/config"
	"github.com/anhtn1980/opennetmanager/internal/platform/db"
)

func init() {
	Register(Command{
		Name:    "migrate",
		Summary: "apply pending database migrations and exit",
		Run:     runMigrate,
	})
}

func runMigrate(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "Usage: onm-server migrate")
		fmt.Fprintln(stderr, "The owner DSN comes from the server configuration: the file named by")
		fmt.Fprintln(stderr, "ONM_DB_OWNER_DSN_FILE or db.owner.dsn_file (plain values in env=dev only).")
		return 2
	}
	fail := func(err error) int {
		fmt.Fprintf(stderr, "onm-server migrate: %v\n", err)
		return 1
	}
	cfg, err := config.Load()
	if err != nil {
		return fail(err)
	}
	dsn, env, err := db.OwnerDSN(cfg)
	if err != nil {
		return fail(err)
	}
	pool, err := db.NewOwnerPool(ctx, dsn)
	if err != nil {
		return fail(err)
	}
	defer pool.Close()
	applied, err := db.Migrate(ctx, pool, env, func(format string, a ...any) {
		fmt.Fprintf(stdout, format+"\n", a...)
	})
	if err != nil {
		return fail(err)
	}
	fmt.Fprintf(stdout, "database is up to date (%d migration(s) applied)\n", len(applied))
	return 0
}
