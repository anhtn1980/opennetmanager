// Command devsim-gen writes the synthetic tier-S simulator fixtures
// (CARD-M1-49) and runs them in the simulator. Run it from the repository
// root; see tools/devsim-gen/README.md.
//
//	devsim-gen generate --set tier-s|special|curated --out DIR
//	devsim-gen verify --fixtures DIR [--devices N] [--neighbours]
//	devsim-gen tier-s [--name NAME]
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/anhtn1980/opennetmanager/tools/devsim-gen/gen"
	"github.com/anhtn1980/opennetmanager/tools/devsim/fixture"
	"github.com/anhtn1980/opennetmanager/tools/devsim/sim"
)

const usage = "usage: devsim-gen generate|verify|tier-s [flags]"

const schemaPath = "schemas/simulator-fixture.schema.json"

func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	flags := flag.NewFlagSet("devsim-gen "+args[0], flag.ContinueOnError)
	flags.SetOutput(out)
	seed := flags.Uint64("seed", gen.DefaultSeed, "generator seed")
	set := flags.String("set", "tier-s", "generate: tier-s (300 devices), special, or curated (the committed subset)")
	dir := flags.String("out", "", "generate: output directory")
	fdbRows := flags.Int("fdb-rows", gen.DefaultFDBRows, "generate: FDB entries of fdb-oversized in the special set")
	fixtures := flags.String("fixtures", "", "verify: directory of fixtures")
	devices := flags.Int("devices", 0, "verify: expected number of fixtures (0: any)")
	neighbours := flags.Bool("neighbours", false, "verify: every LLDP neighbour must be a fixture of the set")
	name := flags.String("name", "onm-devsim-tier-s", "tier-s: prefix of the container and network names")
	timeout := flags.Duration("timeout", 10*time.Minute, "tier-s: how long to wait for the simulator to answer")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "generate":
		if *dir == "" {
			return errors.New("generate: --out is required")
		}
		return generate(*set, *dir, *seed, *fdbRows, out)
	case "verify":
		if *fixtures == "" {
			return errors.New("verify: --fixtures is required")
		}
		return verify(*fixtures, *devices, *neighbours, out)
	case "tier-s":
		return tierS(ctx, *name, *seed, *timeout, out)
	}
	return errors.New(usage)
}

func generate(set, dir string, seed uint64, fdbRows int, out io.Writer) error {
	var err error
	switch set {
	case "tier-s":
		err = gen.Write(dir, gen.TierS(seed))
	case "special":
		err = gen.Write(dir, gen.Special(seed, fdbRows))
	case "curated":
		err = errors.Join(
			gen.Write(filepath.Join(dir, "tier-s"), gen.CuratedTierS(seed)),
			gen.Write(filepath.Join(dir, "special"), gen.CuratedSpecial(seed)))
	default:
		return fmt.Errorf("generate: unknown set %q", set)
	}
	if err == nil {
		fmt.Fprintf(out, "wrote the %s fixtures (seed %d) to %s\n", set, seed, dir)
	}
	return err
}

const (
	sysName       = "1.3.6.1.2.1.1.5.0"
	lldpRemSysCol = "1.0.8802.1.1.2.1.4.1.1.9."
)

// verify loads a set with the simulator's own loader and checks the tier-S
// properties: the number of fixtures, distinct sysNames and, with neighbours,
// that every LLDP neighbour is a fixture of the set.
func verify(dir string, devices int, neighbours bool, out io.Writer) error {
	schema, err := fixture.LoadSchema(schemaPath)
	if err != nil {
		return err
	}
	fixtures, err := schema.LoadAll(dir)
	if err != nil {
		return err
	}
	if devices > 0 && len(fixtures) != devices {
		return fmt.Errorf("%s: %d fixtures, want %d", dir, len(fixtures), devices)
	}
	names := map[string]string{}
	remote := map[string][]string{}
	links := 0
	for _, f := range fixtures {
		var name string
		for _, r := range f.Records {
			v, err := r.Bytes()
			if err != nil {
				return err
			}
			switch {
			case r.OID == sysName:
				name = string(v)
			case strings.HasPrefix(r.OID, lldpRemSysCol):
				remote[f.Spec.ID] = append(remote[f.Spec.ID], string(v))
				links++
			}
		}
		if name == "" {
			return fmt.Errorf("%s: no sysName", f.Dir)
		}
		if other, ok := names[name]; ok {
			return fmt.Errorf("%s: sysName %q is also used by %s", f.Spec.ID, name, other)
		}
		names[name] = f.Spec.ID
	}
	if neighbours {
		for id, list := range remote {
			for _, n := range list {
				if _, ok := names[n]; !ok {
					return fmt.Errorf("%s: LLDP neighbour %q is not a fixture of %s", id, n, dir)
				}
			}
		}
	}
	fmt.Fprintf(out, "ok   %s: %d fixtures, %d distinct sysNames, %d LLDP neighbour entries\n", dir, len(fixtures), len(names), links)
	return nil
}

// tierS generates the full set, verifies it, and runs the simulator smoke check
// on it while sampling the simulator's memory. It reports the time and the
// peak memory (risk R7 in M1_PLAN).
func tierS(ctx context.Context, name string, seed uint64, timeout time.Duration, out io.Writer) (err error) {
	dir, err := os.MkdirTemp("", "onm-tier-s-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	fixtures := filepath.Join(dir, "tier-s")
	if err := generate("tier-s", fixtures, seed, 0, out); err != nil {
		return err
	}
	if err := verify(fixtures, gen.TierSDevices, true, out); err != nil {
		return err
	}
	count := &answerCounter{out: out, seen: map[string]bool{}}
	c := &sim.Config{
		Name: name, Schema: schemaPath, Dir: fixtures, Image: "tools/devsim/image",
		Timeout: timeout, Out: count,
	}
	start := time.Now()
	sampleCtx, stopSampling := context.WithCancel(ctx)
	peak := make(chan float64, 1)
	go func() { peak <- sampleMemory(sampleCtx, name) }()
	smokeErr := c.Smoke(ctx)
	stopSampling()
	elapsed := time.Since(start).Round(time.Second)
	mib := <-peak
	count.flush()
	fmt.Fprintf(out, "tier-s: %d of %d fixtures answered with their sysName in %s; peak simulator memory %.0f MiB\n",
		len(count.seen), gen.TierSDevices, elapsed, mib)
	if smokeErr != nil {
		return smokeErr
	}
	if len(count.seen) != gen.TierSDevices {
		return fmt.Errorf("tier-s: %d fixtures answered, want %d", len(count.seen), gen.TierSDevices)
	}
	return nil
}

// answerCounter passes the smoke output through and counts the addresses whose
// sysName (with sysDescr, sysObjectID and the IF-MIB walks) was checked over
// SNMPv3 authPriv.
type answerCounter struct {
	out  io.Writer
	mu   sync.Mutex
	buf  []byte
	seen map[string]bool
}

var answered = regexp.MustCompile(`^ok +(\S+) +\S+ +v3 auth_priv user .*sysName`)

func (a *answerCounter) Write(p []byte) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.buf = append(a.buf, p...)
	for {
		i := strings.IndexByte(string(a.buf), '\n')
		if i < 0 {
			break
		}
		if m := answered.FindStringSubmatch(string(a.buf[:i])); m != nil {
			a.seen[m[1]] = true
		}
		a.buf = a.buf[i+1:]
	}
	return a.out.Write(p)
}

func (a *answerCounter) flush() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if m := answered.FindStringSubmatch(string(a.buf)); m != nil {
		a.seen[m[1]] = true
	}
	a.buf = nil
}

// sampleMemory polls docker stats for the container until ctx ends and returns
// the highest memory use seen, in MiB.
func sampleMemory(ctx context.Context, container string) float64 {
	peak := 0.0
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		cmd := exec.CommandContext(ctx, "docker", "stats", "--no-stream", "--format", "{{.MemUsage}}", container)
		if b, err := cmd.Output(); err == nil {
			if v, ok := parseMiB(string(b)); ok && v > peak {
				peak = v
			}
		}
		select {
		case <-ctx.Done():
			return peak
		case <-tick.C:
		}
	}
}

// parseMiB reads the used part of "152.3MiB / 15.6GiB".
func parseMiB(s string) (float64, bool) {
	used, _, _ := strings.Cut(strings.TrimSpace(s), "/")
	used = strings.TrimSpace(used)
	units := []struct {
		suffix string
		factor float64
	}{{"GiB", 1024}, {"MiB", 1}, {"KiB", 1.0 / 1024}, {"kB", 1.0 / 1024 / 1.024}, {"MB", 1 / 1.048576}, {"GB", 1000 / 1.048576}, {"B", 1.0 / 1024 / 1024}}
	for _, u := range units {
		if num, ok := strings.CutSuffix(used, u.suffix); ok {
			v, err := strconv.ParseFloat(num, 64)
			return v * u.factor, err == nil
		}
	}
	return 0, false
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:], os.Stdout)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "devsim-gen:", err)
		os.Exit(1)
	}
}
