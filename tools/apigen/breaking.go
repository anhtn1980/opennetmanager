package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const gateLabel = "gate:G1"

// checkBreaking compares api/openapi.yaml in the working tree with the version
// at the merge base of baseRef and HEAD (SPEC-005 §3.6).
func checkBreaking(root, baseRef, labels string) error {
	commit, err := git(root, "merge-base", baseRef, "HEAD")
	if err != nil {
		return fmt.Errorf("no merge base with %q (fetch it first): %w", baseRef, err)
	}
	rev := strings.TrimSpace(string(commit))
	listed, err := git(root, "ls-tree", "--name-only", rev, "--", specPath)
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(listed)) == 0 {
		fmt.Printf("breaking: %s does not exist at %s, nothing to compare\n", specPath, rev)
		return nil
	}
	old, err := git(root, "show", rev+":"+specPath)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "apigen-base-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	basePath := filepath.Join(tmp, "openapi.yaml")
	if err := os.WriteFile(basePath, old, 0o600); err != nil {
		return err
	}
	headPath := filepath.Join(root, specPath)

	broken, err := oasdiffBreaking(basePath, headPath)
	if err != nil {
		return err
	}
	if !broken {
		fmt.Printf("breaking: no breaking change against %s\n", rev)
		return nil
	}
	baseVersion, err := infoVersion(basePath)
	if err != nil {
		return err
	}
	headVersion, err := infoVersion(headPath)
	if err != nil {
		return err
	}
	if err := allowBreaking(labels, baseVersion, headVersion); err != nil {
		return err
	}
	fmt.Printf("breaking: accepted, label %s and info.version %s -> %s\n", gateLabel, baseVersion, headVersion)
	return nil
}

// oasdiffBreaking runs oasdiff and reports whether it found a breaking change.
// WARN findings (potential breaks, such as some tightened constraints) count.
func oasdiffBreaking(base, head string) (bool, error) {
	cmd := exec.Command("go", "tool", "oasdiff", "breaking", "--fail-on", "WARN", base, head)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return false, nil
	case errors.As(err, &exit) && exit.ExitCode() == 1:
		return true, nil
	default:
		return false, fmt.Errorf("oasdiff: %w", err)
	}
}

// allowBreaking accepts a breaking change only with the gate:G1 label (a
// comma-separated list) and a higher info.version.
func allowBreaking(labels, baseVersion, headVersion string) error {
	var problems []string
	if !slices.Contains(strings.Split(labels, ","), gateLabel) {
		problems = append(problems, "the PR does not have label "+gateLabel)
	}
	before, err := semver(baseVersion)
	if err != nil {
		return err
	}
	after, err := semver(headVersion)
	if err != nil {
		return err
	}
	// Before 1.0 a breaking change bumps the minor version; later the major.
	need := 2
	if before[0] > 0 {
		need = 1
	}
	if slices.Compare(after[:need], before[:need]) <= 0 {
		problems = append(problems, fmt.Sprintf("info.version %s -> %s is not a sufficient bump", baseVersion, headVersion))
	}
	if len(problems) > 0 {
		return fmt.Errorf("breaking API change (SPEC-005 §3.6): %s", strings.Join(problems, "; "))
	}
	return nil
}

func semver(v string) ([]int, error) {
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("info.version %q is not major.minor.patch", v)
	}
	out := make([]int, 3)
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("info.version %q is not major.minor.patch", v)
		}
		out[i] = n
	}
	return out, nil
}

func infoVersion(path string) (string, error) {
	var doc struct {
		Info struct {
			Version string `yaml:"version"`
		} `yaml:"info"`
	}
	if err := readYAML(path, &doc); err != nil {
		return "", err
	}
	return doc.Info.Version, nil
}

func git(root string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	cmd.Stderr = os.Stderr
	return cmd.Output()
}
