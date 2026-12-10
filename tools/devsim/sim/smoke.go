package sim

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// clientArgs creates the test client: a container with the net-snmp tools,
// attached to the simulator networks only, running this program's "check".
func (c *Config) clientArgs(image string) []string {
	return []string{
		"create", "--name", c.client(), "--label", label + "=" + c.Name,
		"--network", c.network(0), "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--user", "65534:65534", "--entrypoint", "/check/devsim", image,
		"check", "--isolated", "--schema", "/check/schema.json", "--fixtures", "/check/fixtures",
	}
}

// Smoke starts a simulator, checks every fixture from a client container and
// removes both again.
func (c *Config) Smoke(ctx context.Context) (err error) {
	if err := c.Up(ctx); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, c.Down(context.WithoutCancel(ctx))) }()

	// The simulator itself must not be able to reach beyond its networks.
	routes, err := c.run(ctx, "exec", c.Name, "cat", "/proc/net/route")
	if err != nil {
		return err
	}
	if defaultRoute(routes) {
		return errors.New("the simulator container has a default route")
	}

	dir, err := os.MkdirTemp("", "onm-devsim-check-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := c.stage(ctx, dir); err != nil {
		return err
	}
	if err := readable(dir); err != nil {
		return err
	}
	image, err := imageTag(c.Image)
	if err != nil {
		return err
	}
	steps := [][]string{c.clientArgs(image)}
	for i := 1; i < len(subnets); i++ {
		steps = append(steps, []string{"network", "connect", c.network(i), c.client()})
	}
	steps = append(steps, []string{"cp", dir + string(os.PathSeparator) + ".", c.client() + ":/check"})
	for _, s := range steps {
		if _, err := c.run(ctx, s...); err != nil {
			return err
		}
	}
	if err := c.stream(ctx, "start", "--attach", c.client()); err != nil {
		_ = c.stream(ctx, "logs", "--tail", "60", c.Name)
		return fmt.Errorf("smoke check failed: %w", err)
	}
	return nil
}

// stage collects what the client container needs: this program built for the
// Docker engine, the schema and the fixtures.
func (c *Config) stage(ctx context.Context, dir string) error {
	arch, err := c.run(ctx, "version", "--format", "{{.Server.Arch}}")
	if err != nil {
		return err
	}
	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-o", filepath.Join(dir, "devsim"), "./tools/devsim")
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+strings.TrimSpace(arch))
	build.Stdout, build.Stderr = c.Out, c.Out
	if err := build.Run(); err != nil {
		return fmt.Errorf("go build ./tools/devsim: %w", err)
	}
	schema, err := os.ReadFile(c.Schema)
	if err != nil {
		return err
	}
	if err := write(filepath.Join(dir, "schema.json"), string(schema)); err != nil {
		return err
	}
	return filepath.WalkDir(c.Dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, err := filepath.Rel(c.Dir, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return write(filepath.Join(dir, "fixtures", rel), string(data))
	})
}
