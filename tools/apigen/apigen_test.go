package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAllowBreaking(t *testing.T) {
	for _, tc := range []struct {
		name, labels, base, head string
		ok                       bool
	}{
		{"labelled and minor bump", "wave:1,gate:G1", "0.1.0", "0.2.0", true},
		{"no label", "gate:G0", "0.1.0", "0.2.0", false},
		{"label substring", "gate:G10", "0.1.0", "0.2.0", false},
		{"no bump", "gate:G1", "0.1.0", "0.1.0", false},
		{"patch bump only", "gate:G1", "0.1.0", "0.1.1", false},
		{"downgrade", "gate:G1", "0.2.0", "0.1.0", false},
		{"after 1.0 minor is not enough", "gate:G1", "1.1.0", "1.2.0", false},
		{"after 1.0 major", "gate:G1", "1.1.0", "2.0.0", true},
		{"bad version", "gate:G1", "0.1", "0.2.0", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := allowBreaking(tc.labels, tc.base, tc.head)
			if (err == nil) != tc.ok {
				t.Fatalf("allowBreaking = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}

func TestOasdiffDetectsBreakingChanges(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", specPath))
	if err != nil {
		t.Fatal(err)
	}
	spec := strings.ReplaceAll(string(raw), "\r\n", "\n")
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	mutate := func(old, new string) string {
		if !strings.Contains(spec, old) {
			t.Fatalf("spec no longer contains %q; update the test", old)
		}
		return strings.Replace(spec, old, new, 1)
	}
	base := write("base.yaml", spec)
	for _, tc := range []struct {
		name, head string
		broken     bool
	}{
		{"unchanged", spec, false},
		{"removed path", mutate("\n  /health:\n", "\n  /health-renamed:\n"), true},
		{"nullable request member narrowed", mutate(
			"    MeUpdate:\n      type: object\n      properties:\n        display_name: {type: string, minLength: 1, maxLength: 120}\n        email:\n          type: [string, 'null']\n",
			"    MeUpdate:\n      type: object\n      properties:\n        display_name: {type: string, minLength: 1, maxLength: 120}\n        email:\n          type: string\n"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			broken, err := oasdiffBreaking(base, write("head.yaml", tc.head))
			if err != nil {
				t.Fatal(err)
			}
			if broken != tc.broken {
				t.Fatalf("broken = %v, want %v", broken, tc.broken)
			}
		})
	}
}
