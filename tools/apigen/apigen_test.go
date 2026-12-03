package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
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

// fixture is a minimal contract, so these tests do not depend on api/openapi.yaml.
const fixture = `openapi: 3.1.0
info: {title: fixture, version: 0.1.0}
paths:
  /health:
    get:
      responses:
        "200": {description: ok}
  /me:
    patch:
      requestBody:
        content:
          application/merge-patch+json:
            schema: {$ref: '#/components/schemas/MeUpdate'}
      responses:
        "200": {description: ok}
components:
  schemas:
    MeUpdate:
      type: object
      properties:
        email: {type: [string, 'null']}
`

// mutate returns the fixture with one replacement that must apply.
func mutate(t *testing.T, old, new string) string {
	t.Helper()
	if !strings.Contains(fixture, old) {
		t.Fatalf("fixture does not contain %q", old)
	}
	return strings.Replace(fixture, old, new, 1)
}

func TestMergePatchNullables(t *testing.T) {
	const ref = "schema: {$ref: '#/components/schemas/MeUpdate'}"
	for _, tc := range []struct {
		name, spec string
		ok         bool
	}{
		{"component schema", fixture, true},
		{"inline schema", mutate(t, ref, "schema: {type: object}"), false},
		{"no schema", mutate(t, ref, "example: {}"), false},
		{"composed schema", mutate(t, "    MeUpdate:\n      type: object\n", "    MeUpdate:\n      allOf: [{type: object}]\n"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := openapi3.NewLoader().LoadFromData([]byte(tc.spec))
			if err != nil {
				t.Fatal(err)
			}
			fields, err := mergePatchNullables(doc)
			if (err == nil) != tc.ok {
				t.Fatalf("mergePatchNullables = %v, %v, want ok=%v", fields, err, tc.ok)
			}
			if tc.ok && !slices.Equal(fields, []nullableField{{"MeUpdate", "email"}}) {
				t.Fatalf("fields = %v", fields)
			}
		})
	}
}

func TestImportBlock(t *testing.T) {
	got, err := importBlock(map[string]bool{`alias "example.net/types"`: true, `"net/http"`: true, `"context"`: true})
	want := "\t\"context\"\n\t\"net/http\"\n\n\talias \"example.net/types\"\n"
	if err != nil || got != want {
		t.Fatalf("importBlock = %q, %v", got, err)
	}
}

func TestOasdiffDetectsBreakingChanges(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	base := write("base.yaml", fixture)
	for _, tc := range []struct {
		name, head string
		broken     bool
	}{
		{"unchanged", fixture, false},
		{"removed path", mutate(t, "\n  /health:\n", "\n  /health-renamed:\n"), true},
		{"nullable request member narrowed", mutate(t, "type: [string, 'null']", "type: string"), true},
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
