// Command check-actions-pinned fails when a GitHub workflow uses an action that
// is not pinned to a full commit SHA, or has no top-level permissions block
// (SPEC-004 SEC-082).
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"

	"gopkg.in/yaml.v3"
)

var pinned = regexp.MustCompile(`^[^@\s]+@[0-9a-f]{40}$`)

type workflow struct {
	Permissions any `yaml:"permissions"`
	Jobs        map[string]struct {
		Uses  *string `yaml:"uses"`
		Steps []struct {
			Uses *string `yaml:"uses"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

// check returns the problems found in one workflow file.
func check(data []byte) []string {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var wf workflow
	if err := dec.Decode(&wf); err != nil {
		return []string{"cannot parse: " + err.Error()}
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return []string{"more than one YAML document"}
	}
	var out []string
	if wf.Permissions == nil {
		out = append(out, "no top-level permissions block")
	}
	if len(wf.Jobs) == 0 {
		out = append(out, "no jobs")
	}
	use := func(where string, ref *string) {
		if ref != nil && !pinned.MatchString(*ref) {
			out = append(out, fmt.Sprintf("%s: uses %q is not pinned to a 40-character commit SHA", where, *ref))
		}
	}
	for name, job := range wf.Jobs {
		use("job "+name, job.Uses)
		for i, step := range job.Steps {
			use(fmt.Sprintf("job %s step %d", name, i+1), step.Uses)
		}
	}
	sort.Strings(out)
	return out
}

func run(dir string, w io.Writer) error {
	var files []string
	for _, pattern := range []string{"*.yml", "*.yaml"} {
		m, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil {
			return err
		}
		files = append(files, m...)
	}
	if len(files) == 0 {
		return fmt.Errorf("no workflow files in %s", dir)
	}
	bad := 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		problems := check(data)
		for _, p := range problems {
			fmt.Fprintf(w, "%s: %s\n", filepath.ToSlash(f), p)
		}
		bad += len(problems)
	}
	if bad > 0 {
		return fmt.Errorf("%d problem(s) in workflows", bad)
	}
	fmt.Fprintf(w, "%d workflow file(s): all actions pinned, all declare permissions\n", len(files))
	return nil
}

func main() {
	dir := flag.String("dir", ".github/workflows", "workflow directory")
	flag.Parse()
	if err := run(*dir, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "check-actions-pinned:", err)
		os.Exit(1)
	}
}
