// Command secretscan runs gitleaks over the history reachable from HEAD and over
// the files of HEAD (SPEC-004 SEC-085). The history includes the diffs of merge
// commits, so content that only a merge introduced is found even once removed.
// It closes the ways in which a repository could otherwise switch the scan off:
//
//   - a .gitleaksignore file is rejected: exceptions go into .gitleaks.toml;
//   - an error logged by gitleaks fails the scan, because gitleaks 8.30.1 exits 0
//     when "git log" writes to stderr and it has stopped reading the history;
//   - .gitattributes cannot hide content: history diffs are forced to text, and
//     the files of HEAD are written without applying any attribute.
//
// Inline "gitleaks:allow" comments are ignored.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

const ignoreFile = ".gitleaksignore"

// errorLine matches an error in the log gitleaks writes to stderr with
// --no-color, for example "9:23AM ERR [git] fatal: ...".
var errorLine = regexp.MustCompile(`(?m)^\S+ (ERR|FTL) `)

// verdict decides whether one gitleaks run passed.
func verdict(runErr error, log []byte) error {
	if runErr != nil {
		return runErr
	}
	if errorLine.Match(log) {
		return errors.New("gitleaks logged an error, so the scan is incomplete")
	}
	return nil
}

type scanner struct {
	repo, gitleaks, config string
	out, log               io.Writer
}

func (s *scanner) git(env []string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = s.repo
	cmd.Env = append(os.Environ(), env...)
	cmd.Stderr = s.log
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}

func (s *scanner) run(dir string, args ...string) error {
	args = append(args, "--config", s.config, "--redact", "--no-banner", "--no-color",
		"--verbose", "--ignore-gitleaks-allow")
	cmd := exec.Command(s.gitleaks, args...)
	cmd.Dir = dir
	var log bytes.Buffer
	cmd.Stdout = s.out
	cmd.Stderr = io.MultiWriter(s.log, &log)
	return verdict(cmd.Run(), log.Bytes())
}

// rejectIgnoreFiles fails on any tracked .gitleaksignore, and on an untracked one
// at the top of the repository, where gitleaks would read it too.
func (s *scanner) rejectIgnoreFiles() error {
	tracked, err := s.git(nil, "ls-files", "-z")
	if err != nil {
		return err
	}
	committed, err := s.git(nil, "ls-tree", "-r", "-z", "--name-only", "HEAD")
	if err != nil {
		return err
	}
	for _, name := range strings.Split(tracked+"\x00"+committed, "\x00") {
		if strings.EqualFold(path.Base(name), ignoreFile) {
			return fmt.Errorf("%s is not allowed: exceptions go into .gitleaks.toml", name)
		}
	}
	if _, err := os.Lstat(filepath.Join(s.repo, ignoreFile)); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove %s: exceptions go into .gitleaks.toml", ignoreFile)
	}
	return nil
}

// export writes the files of HEAD into dir exactly as committed. It uses its own
// index, so staged changes do not matter, and the empty tree as the attribute
// source, so export-ignore, working-tree-encoding and the like have no effect.
func (s *scanner) export(dir, index string) error {
	emptyTree, err := s.git(nil, "hash-object", "-t", "tree", "--stdin")
	if err != nil {
		return err
	}
	env := []string{"GIT_INDEX_FILE=" + index}
	if _, err := s.git(env, "read-tree", "HEAD"); err != nil {
		return err
	}
	_, err = s.git(env, "--attr-source="+emptyTree, "-c", "core.autocrlf=false",
		"checkout-index", "-a", "-f", "--prefix="+filepath.ToSlash(dir)+"/")
	return err
}

func (s *scanner) scan() error {
	shallow, err := s.git(nil, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return err
	}
	if shallow != "false" {
		return errors.New("secret scan needs the full history (shallow clone)")
	}
	if err := s.rejectIgnoreFiles(); err != nil {
		return err
	}
	if err := s.run(s.repo, "git", "--log-opts=--full-history --diff-merges=separate --text HEAD", "."); err != nil {
		return fmt.Errorf("history scan: %w", err)
	}
	return s.scanFiles()
}

// scanFiles scans the files of HEAD.
func (s *scanner) scanFiles() error {
	tmp, err := os.MkdirTemp("", "secretscan-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	tree := filepath.Join(tmp, "tree")
	if err := os.Mkdir(tree, 0o700); err != nil {
		return err
	}
	if err := s.export(tree, filepath.Join(tmp, "index")); err != nil {
		return err
	}
	if err := s.run(tree, "dir", "."); err != nil {
		return fmt.Errorf("scan of the files of HEAD: %w", err)
	}
	return nil
}

func main() {
	gitleaks := flag.String("gitleaks", "", "path of the gitleaks binary")
	config := flag.String("config", ".gitleaks.toml", "gitleaks configuration")
	flag.Parse()
	if flag.NArg() > 0 || *gitleaks == "" {
		fmt.Fprintln(os.Stderr, "usage: secretscan -gitleaks PATH [-config FILE]")
		os.Exit(2)
	}
	s := &scanner{repo: ".", out: os.Stdout, log: os.Stderr}
	var err error
	if s.gitleaks, err = filepath.Abs(*gitleaks); err == nil {
		s.config, err = filepath.Abs(*config)
	}
	if err == nil {
		err = s.scan()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "secretscan:", err)
		os.Exit(1)
	}
}
