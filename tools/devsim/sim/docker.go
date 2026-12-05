package sim

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/anhtn1980/opennetmanager/tools/devsim/fixture"
)

// label marks every container and network with the simulator that created it.
// Nothing without the matching label is ever removed.
const label = "onm.devsim"

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,40}$`)

// Config describes one simulator instance.
type Config struct {
	Name    string // prefix of the container and network names
	Schema  string // path of simulator-fixture.schema.json
	Dir     string // directory of fixtures
	Image   string // build context of the simulator image
	Out     io.Writer
	Timeout time.Duration // how long to wait for the simulator to answer

	docker func(ctx context.Context, args ...string) (string, error) // for tests
}

func (c *Config) network(i int) string { return fmt.Sprintf("%s-net%d", c.Name, i+1) }

func (c *Config) client() string { return c.Name + "-client" }

func (c *Config) run(ctx context.Context, args ...string) (string, error) {
	if c.docker != nil {
		return c.docker(ctx, args...)
	}
	var out, errOut bytes.Buffer
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("docker %s: %w: %s", args[0], err, strings.TrimSpace(errOut.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

// stream runs docker with its output copied to c.Out.
func (c *Config) stream(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Stdout, cmd.Stderr = c.Out, c.Out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("docker %s: %w", args[0], err)
	}
	return nil
}

func (c *Config) load() ([]*fixture.Fixture, error) {
	if !namePattern.MatchString(c.Name) {
		return nil, fmt.Errorf("name %q: want %s", c.Name, namePattern)
	}
	schema, err := fixture.LoadSchema(c.Schema)
	if err != nil {
		return nil, err
	}
	fixtures, err := schema.LoadAll(c.Dir)
	if err != nil {
		return nil, err
	}
	return fixtures, ranges(fixtures)
}

// imageTag names the image after the content of its build context, so that
// checkouts with different contexts do not replace each other's image.
func imageTag(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return "", err
		}
		data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
		fmt.Fprintf(h, "%s\x00%d\x00%s", e.Name(), len(data), data)
	}
	return "onm-devsim:" + hex.EncodeToString(h.Sum(nil))[:12], nil
}

// readable makes a tree readable for the unprivileged users in the containers,
// whatever the umask of this process; "docker cp" keeps the modes.
func readable(root string) error {
	return filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		mode := info.Mode().Perm() | 0o644
		if e.IsDir() {
			mode = 0o755
		}
		return os.Chmod(path, mode)
	})
}

// networkArgs creates an isolated bridge: no route to other networks, no NAT
// and, where the engine supports it, no host address on the bridge.
func (c *Config) networkArgs(i int) []string {
	base := subnets[i].Addr().As4()
	host := func(last byte) string {
		b := base
		b[3] = last
		return netip.AddrFrom4(b).String()
	}
	return []string{
		"network", "create", "--driver", "bridge", "--internal",
		"--opt", "com.docker.network.bridge.gateway_mode_ipv4=isolated",
		"--subnet", subnets[i].String(),
		"--gateway", host(254),
		// Docker hands out addresses above the fixtures only.
		"--ip-range", host(fixture.MaxHostOctet+1) + "/27",
		"--label", label + "=" + c.Name,
		c.network(i),
	}
}

// primary is the simulator's own address in network i.
func primary(i int) string {
	b := subnets[i].Addr().As4()
	b[3] = 253
	return netip.AddrFrom4(b).String()
}

func (c *Config) createArgs(image string) []string {
	return []string{
		"create", "--name", c.Name, "--label", label + "=" + c.Name,
		"--network", c.network(0), "--ip", primary(0),
		// NET_ADMIN adds the fixture addresses inside the container's own network
		// namespace; SETUID and SETGID drop to "nobody" afterwards.
		"--cap-drop", "ALL", "--cap-add", "NET_ADMIN", "--cap-add", "SETUID", "--cap-add", "SETGID",
		"--security-opt", "no-new-privileges", "--pids-limit", "128",
		image,
	}
}

// minEngine is the first Docker Engine that accepts gateway_mode_ipv4=isolated.
// Older engines refuse it or may ignore it, leaving a host address on the bridge.
const minEngine = 28

func (c *Config) checkEngine(ctx context.Context) error {
	version, err := c.run(ctx, "version", "--format", "{{.Server.Version}}")
	if err != nil {
		return err
	}
	first, _, _ := strings.Cut(version, ".")
	if major, err := strconv.Atoi(first); err != nil || major < minEngine {
		return fmt.Errorf("docker engine %q: the isolated networks need %d.0 or later", version, minEngine)
	}
	return nil
}

// Up builds the image, creates the networks and starts the simulator. It
// returns once the simulator answers. On failure it removes what it created.
func (c *Config) Up(ctx context.Context) (err error) {
	fixtures, err := c.load()
	if err != nil {
		return err
	}
	if err := c.checkEngine(ctx); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "onm-devsim-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := Render(fixtures, dir); err != nil {
		return err
	}
	if err := readable(dir); err != nil {
		return err
	}
	image, err := imageTag(c.Image)
	if err != nil {
		return err
	}
	if err := c.stream(ctx, "build", "--tag", image, c.Image); err != nil {
		return err
	}

	// Refuse to start over an existing instance before creating anything, so the
	// clean-up below can only meet objects of this call.
	for _, probe := range c.objects() {
		if _, err := c.run(ctx, probe.kind, "inspect", probe.name); err == nil {
			return fmt.Errorf("%s %s already exists: run \"down\" first or choose another name", probe.kind, probe.name)
		}
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, c.Down(context.WithoutCancel(ctx)))
		}
	}()
	steps := [][]string{}
	for i := range subnets {
		steps = append(steps, c.networkArgs(i))
	}
	steps = append(steps, c.createArgs(image))
	for i := 1; i < len(subnets); i++ {
		steps = append(steps, []string{"network", "connect", "--ip", primary(i), c.network(i), c.Name})
	}
	steps = append(steps,
		[]string{"cp", dir + string(os.PathSeparator) + ".", c.Name + ":" + mountDir},
		[]string{"start", c.Name})
	for _, s := range steps {
		if _, err := c.run(ctx, s...); err != nil {
			return err
		}
	}
	if err := c.wait(ctx, fixtures[0]); err != nil {
		_ = c.stream(ctx, "logs", "--tail", "60", c.Name)
		return err
	}
	fmt.Fprintf(c.Out, "simulator %s serves %d fixtures on networks %s, %s, %s\n",
		c.Name, len(fixtures), c.network(0), c.network(1), c.network(2))
	return nil
}

// wait polls from inside the container. All engines start answering together.
func (c *Config) wait(ctx context.Context, f *fixture.Fixture) error {
	args := append([]string{"exec", c.Name, "snmpget"}, credentials(f)[0].args()...)
	args = append(args, "-t", "1", "-r", "0", f.Address.String(), "1.3.6.1.2.1.1.1.0")
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	start := time.Now()
	for {
		_, err := c.run(ctx, args...)
		if err == nil {
			fmt.Fprintf(c.Out, "simulator answered after %s\n", time.Since(start).Round(time.Second))
			return nil
		}
		state, _ := c.run(ctx, "inspect", "--format", "{{.State.Running}}", c.Name)
		if state == "false" {
			return errors.New("the simulator container stopped")
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("the simulator did not answer within %s: %w", c.Timeout, err)
		case <-time.After(time.Second):
		}
	}
}

type object struct{ kind, name string }

// objects lists what an instance may own, in the order of removal.
func (c *Config) objects() []object {
	out := []object{{"container", c.client()}, {"container", c.Name}}
	for i := range subnets {
		out = append(out, object{"network", c.network(i)})
	}
	return out
}

// Down removes the containers and networks of this instance. Objects that do not
// carry its label are left alone and reported.
func (c *Config) Down(ctx context.Context) error {
	if !namePattern.MatchString(c.Name) {
		return fmt.Errorf("name %q: want %s", c.Name, namePattern)
	}
	var errs []error
	for _, o := range c.objects() {
		field := ".Labels"
		if o.kind == "container" {
			field = ".Config.Labels"
		}
		owner, err := c.run(ctx, o.kind, "inspect", "--format", fmt.Sprintf("{{index %s %q}}", field, label), o.name)
		if err != nil {
			if !strings.Contains(strings.ToLower(err.Error()), "no such") && !strings.Contains(err.Error(), "not found") {
				errs = append(errs, err)
			}
			continue
		}
		if owner != c.Name {
			errs = append(errs, fmt.Errorf("%s %s was not created by this simulator: left in place", o.kind, o.name))
			continue
		}
		rm := []string{o.kind, "rm", o.name}
		if o.kind == "container" {
			rm = []string{"container", "rm", "--force", "--volumes", o.name}
		}
		if _, err := c.run(ctx, rm...); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
