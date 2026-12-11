package main

import (
	"context"
	"fmt"
	"io"

	"github.com/anhtn1980/opennetmanager/internal/audit"
	"github.com/anhtn1980/opennetmanager/internal/platform/config"
	"github.com/anhtn1980/opennetmanager/internal/platform/db"
	"github.com/anhtn1980/opennetmanager/internal/platform/metrics"
)

func init() {
	Register(Command{Name: "audit", Summary: "verify the audit hash chain", Run: runAudit})
}

func runAudit(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || args[0] != "verify" {
		fmt.Fprintln(stderr, "Usage: onm-server audit verify")
		return 2
	}
	fail := func(err error) int {
		fmt.Fprintf(stderr, "onm-server audit verify: %v\n", err)
		return 1
	}
	cfg, err := config.Load()
	if err != nil {
		return fail(err)
	}
	pool, err := db.NewAppPool(ctx, cfg.Database.App.Value.Reveal())
	if err != nil {
		return fail(err)
	}
	defer pool.Close()

	registry, err := metrics.New()
	if err != nil {
		return fail(err)
	}
	security, err := registry.Security()
	if err != nil {
		return fail(err)
	}
	if err := audit.Verify(ctx, pool, security); err != nil {
		return fail(err)
	}
	fmt.Fprintln(stdout, "Audit hash chain verified.")
	return 0
}
