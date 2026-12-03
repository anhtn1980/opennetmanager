// Command check-lockfiles fails when a lockfile is missing or out of sync with
// its manifest (SPEC-004 SEC-080). It covers every tracked go.mod and
// package.json, so a new module or package is checked without editing this file.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path"
	"runtime"
	"strings"
)

// required lockfiles must be tracked whatever else the repository holds.
var required = []string{"go.sum", "tools/apigen/package-lock.json"}

// missing returns the lockfiles that should be tracked but are not.
func missing(tracked []string, needsSum func(gomod string) bool) []string {
	have := map[string]bool{}
	for _, f := range tracked {
		have[f] = true
	}
	want := append([]string{}, required...)
	for _, f := range tracked {
		switch path.Base(f) {
		case "package.json":
			want = append(want, path.Join(path.Dir(f), "package-lock.json"))
		case "go.mod":
			if needsSum(f) {
				want = append(want, path.Join(path.Dir(f), "go.sum"))
			}
		}
	}
	var out []string
	for _, w := range want {
		if !have[w] {
			out = append(out, w)
			have[w] = true // report once
		}
	}
	return out
}

func hasRequire(gomod string) bool {
	data, err := os.ReadFile(gomod)
	return err != nil || strings.Contains(string(data), "require")
}

func command(dir, name string, args ...string) error {
	fmt.Printf("== %s: %s %s\n", dir, name, strings.Join(args, " "))
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, os.Stdout, os.Stderr
	return cmd.Run()
}

func run() error {
	out, err := exec.Command("git", "ls-files", "-z").Output()
	if err != nil {
		return fmt.Errorf("git ls-files: %w", err)
	}
	tracked := strings.Split(strings.TrimRight(string(out), "\x00"), "\x00")
	if m := missing(tracked, hasRequire); len(m) > 0 {
		return fmt.Errorf("lockfile(s) not committed: %s", strings.Join(m, ", "))
	}
	npm := "npm"
	if runtime.GOOS == "windows" {
		npm = "npm.cmd"
	}
	var failed []string
	for _, f := range tracked {
		dir := path.Dir(f)
		switch path.Base(f) {
		case "go.mod":
			err = command(dir, "go", "mod", "tidy", "-diff")
		case "package.json":
			// npm ci refuses a lockfile that does not satisfy package.json.
			err = command(dir, npm, "ci", "--dry-run", "--ignore-scripts", "--no-audit", "--no-fund")
		default:
			continue
		}
		if err != nil {
			failed = append(failed, f)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("lockfile out of sync for: %s", strings.Join(failed, ", "))
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "check-lockfiles:", err)
		os.Exit(1)
	}
}
