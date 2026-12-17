// Command fixturelint fails when a test fixture is not synthetic (SEC-085,
// CARD-M1-49). Run it from the repository root with the directories to check:
//
//	fixturelint [--schema FILE] DIR [DIR ...]
//
// Every directory holding a fixture.yaml or fixture.json must pass the
// simulator loader, and every file must hold only documentation addresses,
// documentation or locally administered MACs, example domains and test-only
// credentials. See tools/devsim-gen/README.md.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/anhtn1980/opennetmanager/tools/fixturelint/lint"
)

func run(args []string, out io.Writer) error {
	flags := flag.NewFlagSet("fixturelint", flag.ContinueOnError)
	flags.SetOutput(out)
	schema := flags.String("schema", "schemas/simulator-fixture.schema.json", "fixture schema")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() == 0 {
		return errors.New("usage: fixturelint [--schema FILE] DIR [DIR ...]")
	}
	l, err := lint.New(*schema)
	if err != nil {
		return err
	}
	findings, err := l.Run(flags.Args()...)
	if err != nil {
		return err
	}
	for _, f := range findings {
		fmt.Fprintln(out, f)
	}
	if len(findings) > 0 {
		return fmt.Errorf("%d finding(s): fixtures must be synthetic (SEC-085)", len(findings))
	}
	fmt.Fprintf(out, "fixturelint: ok (%v)\n", flags.Args())
	return nil
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "fixturelint:", err)
		os.Exit(1)
	}
}
