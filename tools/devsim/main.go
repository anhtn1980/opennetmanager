// Command devsim is the SNMP device simulator used by tests (CARD-M1-11). It
// serves fixtures (SPEC-003 section 3.16) with snmpsim on documentation
// addresses inside isolated Docker networks. Run it from the repository root;
// see tools/devsim/README.md.
//
//	devsim validate|up|smoke   load the fixtures; start; start, check and stop
//	devsim down                remove the containers and networks of --name
//	devsim check               query a running simulator (net-snmp on PATH)
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"github.com/anhtn1980/opennetmanager/tools/devsim/fixture"
	"github.com/anhtn1980/opennetmanager/tools/devsim/sim"
)

const usage = "usage: devsim validate|up|down|smoke|check [flags]"

func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	command := args[0]
	c := &sim.Config{Out: out}
	flags := flag.NewFlagSet("devsim "+command, flag.ContinueOnError)
	flags.SetOutput(out)
	flags.StringVar(&c.Name, "name", "onm-devsim", "prefix of the container and network names")
	flags.StringVar(&c.Schema, "schema", "schemas/simulator-fixture.schema.json", "fixture schema")
	flags.StringVar(&c.Dir, "fixtures", "tools/devsim/testdata", "directory of fixtures")
	flags.StringVar(&c.Image, "image", "tools/devsim/image", "build context of the simulator image")
	flags.DurationVar(&c.Timeout, "timeout", 3*time.Minute, "how long to wait for the simulator to answer")
	isolated := flags.Bool("isolated", false, "check: also require that there is no default route")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return errors.New(usage)
	}
	load := func() ([]*fixture.Fixture, error) {
		schema, err := fixture.LoadSchema(c.Schema)
		if err != nil {
			return nil, err
		}
		return schema.LoadAll(c.Dir)
	}
	switch command {
	case "validate":
		fixtures, err := load()
		for _, f := range fixtures {
			fmt.Fprintf(out, "ok   %s %s: %d records\n", f.Address, f.Spec.ID, len(f.Records))
		}
		return err
	case "up":
		return c.Up(ctx)
	case "down":
		return c.Down(ctx)
	case "smoke":
		return c.Smoke(ctx)
	case "check":
		fixtures, err := load()
		if err != nil {
			return err
		}
		if *isolated {
			if err := sim.CheckIsolation(out); err != nil {
				return err
			}
		}
		return sim.NewChecker(out).Check(ctx, fixtures)
	}
	return errors.New(usage)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:], os.Stdout)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "devsim:", err)
		os.Exit(1)
	}
}
