package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"github.com/anhtn1980/opennetmanager/internal/app"
	"github.com/anhtn1980/opennetmanager/internal/logging"
	"github.com/anhtn1980/opennetmanager/internal/platform/config"
)

func init() {
	Register(Command{Name: "serve", Summary: "start the server", Run: runServe})
}

func runServe(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("onm-server serve", flag.ContinueOnError)
	flags.SetOutput(stderr)
	migrateOnly := flags.Bool("migrate-only", false, "apply pending migrations and exit")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		flags.Usage()
		return 2
	}
	if *migrateOnly {
		return runMigrate(ctx, nil, stdout, stderr)
	}

	cfg, err := config.Load()
	if err == nil {
		var level slog.Level
		if err = level.UnmarshalText([]byte(strings.ToUpper(cfg.Log.Level))); err == nil {
			logger := logging.New(stdout, logging.Options{Component: "server", Level: level})
			var server *app.Application
			server, err = app.New(ctx, app.Deps{Config: cfg, Logger: logger}, app.Options{})
			if err == nil {
				defer server.Close()
				err = server.Run(ctx)
			}
		}
	}
	if err != nil {
		fmt.Fprintf(stderr, "onm-server serve: %v\n", err)
		return 1
	}
	return 0
}
