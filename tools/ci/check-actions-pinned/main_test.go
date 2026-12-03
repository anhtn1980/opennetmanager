package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sha = "3d3c42e5aac5ba805825da76410c181273ba90b1"

func TestCheck(t *testing.T) {
	const head = "permissions:\n  contents: read\njobs:\n  a:\n"
	cases := map[string]struct{ doc, want string }{
		"pinned":          {head + "    steps:\n      - uses: actions/checkout@" + sha + " # v7\n      - run: echo\n", ""},
		"tag":             {head + "    steps:\n      - uses: actions/checkout@v7\n", "not pinned"},
		"short sha":       {head + "    steps:\n      - uses: actions/checkout@3d3c42e\n", "not pinned"},
		"local action":    {head + "    steps:\n      - uses: ./.github/actions/x\n", "not pinned"},
		"docker tag":      {head + "    steps:\n      - uses: docker://alpine:3\n", "not pinned"},
		"empty uses":      {head + "    steps:\n      - uses: ''\n", "not pinned"},
		"reusable":        {head + "    uses: o/r/.github/workflows/w.yml@main\n", "not pinned"},
		"flow style":      {head + "    steps: [{uses: a/b@main}]\n", "not pinned"},
		"alias":           {"permissions: {}\nx: &s [{uses: a/b@main}]\njobs:\n  a:\n    steps: *s\n", "not pinned"},
		"no permissions":  {"jobs:\n  a:\n    permissions: {}\n    steps: []\n", "no top-level permissions"},
		"two documents":   {head + "    steps: []\n---\njobs: {}\n", "more than one"},
		"unparseable":     {"jobs: [", "cannot parse"},
		"not a workflow":  {"permissions: {}\n", "no jobs"},
		"empty perms map": {"permissions: {}\njobs:\n  a:\n    steps: []\n", ""},
	}
	for name, c := range cases {
		got := strings.Join(check([]byte(c.doc)), "\n")
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

func TestRepositoryWorkflows(t *testing.T) {
	if err := run("../../../.github/workflows", io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestRunFailsOnBadOrMissing(t *testing.T) {
	dir := t.TempDir()
	if err := run(dir, io.Discard); err == nil {
		t.Error("empty directory accepted")
	}
	bad := "jobs:\n  a:\n    steps:\n      - uses: a/b@v1\n"
	if err := os.WriteFile(filepath.Join(dir, "x.yaml"), []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(dir, io.Discard); err == nil {
		t.Error("unpinned workflow accepted")
	}
}
