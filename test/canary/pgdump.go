package canary

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/anhtn1980/opennetmanager/internal/redact"
)

// Dump describes a pg_dump run against a test database.
type Dump struct {
	// DSN is the libpq connection string or URL of the test database. Use a
	// role that can read every table.
	DSN string
	// Bin is the pg_dump executable; "pg_dump" from PATH when empty.
	Bin string
	// Env, when not nil, replaces the environment of the process.
	Env []string
}

// Data returns the output of pg_dump --data-only.
func (d Dump) Data(ctx context.Context) ([]byte, error) {
	if d.DSN == "" {
		return nil, errors.New("canary: pg_dump needs a DSN")
	}
	bin := d.Bin
	if bin == "" {
		bin = "pg_dump"
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, "--data-only", "--no-password", "--dbname="+d.DSN)
	cmd.Stdout, cmd.Stderr, cmd.Env = &stdout, &stderr, d.Env
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("canary: pg_dump: %w: %s", err, redact.String(strings.TrimSpace(stderr.String())))
	}
	if stdout.Len() == 0 {
		return nil, errors.New("canary: pg_dump produced no output")
	}
	return stdout.Bytes(), nil
}

// AssertCleanDump fails the test if the database dump contains a secret, or if
// the dump cannot be taken (a missing pg_dump is a failure, not a skip).
func (s *Set) AssertCleanDump(t testing.TB, ctx context.Context, d Dump) {
	t.Helper()
	data, err := d.Data(ctx)
	if err != nil {
		t.Error(err)
		return
	}
	s.AssertClean(t, "database dump", data)
}
