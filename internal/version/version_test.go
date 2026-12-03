package version

import (
	"runtime"
	"strings"
	"testing"
)

func TestGetDefaults(t *testing.T) {
	i := Get()
	if i.Version != "dev" || i.Commit != "unknown" || i.Date != "unknown" {
		t.Fatalf("unexpected defaults: %+v", i)
	}
	if i.GoVersion != runtime.Version() {
		t.Fatalf("GoVersion = %q, want %q", i.GoVersion, runtime.Version())
	}
}

func TestStringContainsAllFields(t *testing.T) {
	s := Info{Version: "1.2.3", Commit: "abc", Date: "2026-01-02", GoVersion: "go1.24", Platform: "linux/amd64"}.String()
	for _, want := range []string{"version=1.2.3", "commit=abc", "date=2026-01-02", "go=go1.24", "platform=linux/amd64"} {
		if !strings.Contains(s, want) {
			t.Errorf("String() = %q, missing %q", s, want)
		}
	}
}
