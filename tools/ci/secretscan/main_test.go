package main

import (
	"errors"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerdict(t *testing.T) {
	clean := "9:23AM INF 3 commits scanned.\n9:23AM INF no leaks found\n"
	if err := verdict(nil, []byte(clean)); err != nil {
		t.Errorf("clean log: %v", err)
	}
	for _, log := range []string{
		"9:23AM ERR [git] fatal: bad revision 'x'\n9:23AM INF no leaks found\n",
		"9:23AM INF a\n9:23AM ERR stderr is not empty\n",
		"12:01PM FTL cannot load config\n",
	} {
		if verdict(nil, []byte(log)) == nil {
			t.Errorf("accepted: %q", log)
		}
	}
	if verdict(errors.New("exit status 1"), []byte(clean)) == nil {
		t.Error("a failing exit status was accepted")
	}
}

// syntheticKey builds a random string in AWS access key ID format at run time, so
// that no such string is ever committed. Distinct characters keep its entropy
// above the rule's threshold.
func syntheticKey() string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	var b strings.Builder
	for _, i := range rand.Perm(len(alphabet))[:16] {
		b.WriteByte(alphabet[i])
	}
	return "AKIA" + b.String()
}

type repo struct {
	t   *testing.T
	dir string
}

func newRepo(t *testing.T) *repo {
	r := &repo{t, t.TempDir()}
	r.git("init", "-q")
	for k, v := range map[string]string{
		"user.name": "probe", "user.email": "probe@example.test",
		"core.autocrlf": "false", "commit.gpgsign": "false",
	} {
		r.git("config", k, v)
	}
	r.commit("README", "probe\n")
	return r
}

func (r *repo) git(args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *repo) write(name, content string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(r.dir, name), []byte(content), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repo) commit(name, content string) {
	r.t.Helper()
	r.write(name, content)
	r.git("add", "-f", name)
	r.git("commit", "-q", "-m", name)
}

// TestProbes runs the real scanner on scratch repositories. "make
// security-secrets" sets GITLEAKS_BIN; without it the probes are skipped.
func TestProbes(t *testing.T) {
	bin := os.Getenv("GITLEAKS_BIN")
	if bin == "" {
		t.Skip("GITLEAKS_BIN is not set")
	}
	config, err := filepath.Abs("../../../.gitleaks.toml")
	if err != nil {
		t.Fatal(err)
	}
	secret := "key = " + syntheticKey() + "\n"
	// The one allow entry of .gitleaks.toml covers this placeholder in this file
	// only. The values are assembled here so that this file does not match.
	const allowedPath = "internal/api/httpx/validate_test.go"
	token := func(v string) string { return `{"setup_token":"` + v + `"}` + "\n" }
	placeholder := token("01234567" + "89abcdef")
	// at commits content under a path with directories.
	at := func(name, content string) func(*repo) {
		return func(r *repo) {
			if err := os.MkdirAll(filepath.Join(r.dir, filepath.Dir(name)), 0o700); err != nil {
				r.t.Fatal(err)
			}
			r.commit(name, content)
		}
	}
	// removed commits a secret and deletes it again: only the history has it.
	removed := func(r *repo) {
		r.commit("planted.txt", secret)
		r.git("rm", "-q", "planted.txt")
		r.git("commit", "-q", "-m", "remove")
	}
	// merged introduces a secret in a merge commit, which "git log -p" shows only
	// with --diff-merges.
	merged := func(r *repo) {
		main := r.git("symbolic-ref", "--short", "HEAD")
		r.git("checkout", "-q", "-b", "side")
		r.commit("side.txt", "side\n")
		r.git("checkout", "-q", main)
		r.git("merge", "-q", "--no-ff", "--no-commit", "side")
		r.commit("planted.txt", secret)
	}
	for name, tc := range map[string]struct {
		setup func(*repo)
		want  string // part of the expected error; empty means the scan passes
		files bool   // the scan of the files of HEAD must find the secret on its own
	}{
		"clean":               {setup: func(*repo) {}},
		"allowed placeholder": {setup: at(allowedPath, placeholder)},
		"placeholder in another file": {
			setup: at("internal/api/httpx/other_test.go", placeholder), want: "history scan", files: true},
		"placeholder under another root": {
			setup: at("copy/"+allowedPath, placeholder), want: "history scan", files: true},
		"other value in the allowed file": {
			setup: at(allowedPath, token("fedcba98"+"76543210")), want: "history scan", files: true},
		"secret in history":      {setup: removed, want: "history scan"},
		"secret in merge commit": {setup: merged, want: "history scan", files: true},
		"secret in merge commit, removed later": {setup: func(r *repo) {
			merged(r)
			r.git("rm", "-q", "planted.txt")
			r.git("commit", "-q", "-m", "remove")
		}, want: "history scan"},
		"tracked ignore file": {setup: func(r *repo) {
			removed(r)
			r.commit(ignoreFile, "anything\n")
		}, want: "not allowed"},
		"nested ignore file": {setup: func(r *repo) {
			if err := os.Mkdir(filepath.Join(r.dir, "sub"), 0o700); err != nil {
				r.t.Fatal(err)
			}
			r.commit("sub/"+ignoreFile, "anything\n")
		}, want: "not allowed"},
		"untracked ignore file": {setup: func(r *repo) { r.write(ignoreFile, "anything\n") }, want: "remove " + ignoreFile},
		"git error": {setup: func(r *repo) {
			removed(r)
			r.commit(".gitattributes", "!x text\n") // git warns about negative patterns
		}, want: "history scan: gitleaks logged an error"},
		"attributes hiding history": {setup: func(r *repo) {
			r.commit(".gitattributes", "planted.txt -diff export-ignore\n")
			removed(r)
		}, want: "history scan"},
		"attributes hiding merge content": {setup: func(r *repo) {
			r.commit(".gitattributes", "planted.txt -diff export-ignore\n")
			merged(r)
		}, want: "history scan", files: true},
		"attributes rewriting merge content": {setup: func(r *repo) {
			merged(r)
			r.commit(".gitattributes", "planted.txt working-tree-encoding=UTF-16LE\n")
		}, want: "history scan", files: true},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRepo(t)
			tc.setup(r)
			var log strings.Builder
			s := &scanner{repo: r.dir, gitleaks: bin, config: config, out: io.Discard, log: &log}
			err := s.scan()
			switch {
			case tc.want == "" && err != nil:
				t.Errorf("scan failed: %v\n%s", err, log.String())
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Errorf("error = %v, want %q\n%s", err, tc.want, log.String())
			}
			if tc.files {
				if err := s.scanFiles(); err == nil {
					t.Errorf("the files of HEAD passed\n%s", log.String())
				}
			}
		})
	}
}
