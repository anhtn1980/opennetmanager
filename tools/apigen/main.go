// Command apigen turns api/openapi.yaml into generated code and checks the
// contract (CARD-M1-05). It is a separate Go module so that the generators and
// their dependencies never enter the server's module graph.
//
//	go run . gen          regenerate internal/api/gen
//	go run . permissions  compare the Spectral permission list with the catalogue
//	go run . breaking     fail on a breaking change against a base git ref
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

const (
	specPath     = "api/openapi.yaml"
	spectralPath = "api/.spectral.yaml"
	genDir       = "internal/api/gen"
	modulePath   = "github.com/anhtn1980/opennetmanager"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "apigen:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: apigen gen|permissions|breaking [flags]")
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	rootFlag := fs.String("root", "../..", "repository root")
	base := fs.String("base", "origin/main", "git ref to compare against (breaking)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	root, err := filepath.Abs(*rootFlag)
	if err != nil {
		return err
	}
	switch args[0] {
	case "gen":
		return generate(root)
	case "permissions":
		return checkPermissions(root)
	case "breaking":
		return checkBreaking(root, *base, os.Getenv("PR_LABELS"))
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}
