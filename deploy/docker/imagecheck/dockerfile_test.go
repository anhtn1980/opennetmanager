package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// These tests hold the image rules that can be checked without Docker; the built
// image is checked by deploy/docker/verify.sh.

var digestPinned = regexp.MustCompile(`@sha256:[0-9a-f]{64}$`)

// instructions returns the Dockerfile instructions, continuation lines joined.
func instructions(t *testing.T) [][]string {
	t.Helper()
	data, err := os.ReadFile("../Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	var out [][]string
	text := strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\\\n", " ")
	for line := range strings.SplitSeq(text, "\n") {
		if f := strings.Fields(line); len(f) > 0 && !strings.HasPrefix(f[0], "#") {
			out = append(out, f)
		}
	}
	return out
}

func TestDockerfile(t *testing.T) {
	var images []string
	var final [][]string
	for _, in := range instructions(t) {
		switch in[0] {
		case "FROM":
			i := slices.IndexFunc(in[1:], func(s string) bool { return !strings.HasPrefix(s, "--") })
			images = append(images, in[1+i])
			final = nil
		case "ARG":
			name, _, _ := strings.Cut(in[1], "=")
			if !slices.Contains([]string{"TARGETOS", "TARGETARCH", "VERSION", "COMMIT", "DATE"}, name) {
				t.Errorf("unexpected build argument %s: arguments are recorded in the image history", name)
			}
		case "ADD":
			t.Error("use COPY, not ADD")
		}
		final = append(final, in)
	}
	for _, image := range images {
		if !digestPinned.MatchString(image) {
			t.Errorf("base image %s is not pinned by digest (SEC-081)", image)
		}
	}
	if len(images) == 0 || !strings.HasPrefix(images[len(images)-1], "gcr.io/distroless/static") {
		t.Fatalf("final stage must be distroless/static, got %v", images)
	}
	var user, entrypoint string
	for _, in := range final {
		switch in[0] {
		case "RUN":
			t.Error("the final stage must not run commands")
		case "USER":
			user = strings.Join(in[1:], " ")
		case "ENTRYPOINT":
			entrypoint = strings.Join(in[1:], " ")
		}
	}
	if user != "65532:65532" {
		t.Errorf("USER = %q, want the non-root numeric 65532:65532 (SEC-073)", user)
	}
	if entrypoint != `["/onm-server"]` {
		t.Errorf("ENTRYPOINT = %q", entrypoint)
	}
}

func TestToolImagesPinned(t *testing.T) {
	data, err := os.ReadFile("../../../make/image.mk")
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`(?m)^[A-Z]+_IMAGE\s*:?=\s*(\S+)`).FindAllStringSubmatch(string(data), -1)
	if len(found) != 3 {
		t.Fatalf("want the BuildKit, Syft and Grype images, got %v", found)
	}
	for _, m := range found {
		if !digestPinned.MatchString(m[1]) {
			t.Errorf("tool image %s is not pinned by digest", m[1])
		}
	}
}
