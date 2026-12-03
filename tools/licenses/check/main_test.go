package main

import (
	"io"
	"os"
	"slices"
	"strings"
	"testing"
)

func repositoryPolicy(t *testing.T) *policy {
	t.Helper()
	data, err := os.ReadFile("../policy.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p, err := loadPolicy(data)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRepositoryPolicyAllowList(t *testing.T) {
	want := []string{"MIT", "BSD-2-Clause", "BSD-3-Clause", "Apache-2.0", "ISC", "MPL-2.0", "0BSD"}
	if got := repositoryPolicy(t).Allow; !slices.Equal(got, want) {
		t.Errorf("allow = %v; changing it is a G1 decision", got)
	}
}

func TestAllowed(t *testing.T) {
	p := repositoryPolicy(t)
	for expr, want := range map[string]bool{
		"MIT": true, "(MIT OR GPL-3.0)": true, "GPL-3.0 OR MIT": true, "MIT AND ISC": true,
		"(GPL-3.0 OR LGPL-3.0) AND MIT": false, "MIT AND GPL-3.0": false, "GPL-3.0": false,
		"MIT*": false, "Unknown": false, "": false, "Custom: LICENSE": false,
		"Apache-2.0 WITH LLVM-exception": false, "(MIT": false, "MIT)": false, "MIT ISC": false,
	} {
		if got := p.allowed(expr); got != want {
			t.Errorf("allowed(%q) = %v", expr, got)
		}
	}
}

func TestExceptionsAndToolsOnly(t *testing.T) {
	p, err := loadPolicy([]byte(`
allow: [MIT]
exceptions:
  - {ecosystem: go, package: a, version: any, license: EPL-2.0, reason: r, approval: u}
  - {ecosystem: npm, package: b, version: 1.0.0, license: EPL-2.0, dev_only: true, reason: r, approval: u}
tools_only:
  - {name: lint, license: GPL-3.0, reason: r}
`))
	if err != nil {
		t.Fatal(err)
	}
	deps := []dependency{
		{ecosystem: "go", name: "a", license: "EPL-2.0"},                               // excepted
		{ecosystem: "npm", name: "a", license: "EPL-2.0"},                              // other ecosystem
		{ecosystem: "npm", name: "b", version: "1.0.0", license: "EPL-2.0", dev: true}, // excepted
		{ecosystem: "npm", name: "b", version: "1.0.1", license: "EPL-2.0", dev: true}, // other version
		{ecosystem: "npm", name: "b", version: "1.0.0", license: "EPL-2.0"},            // shipped
		{ecosystem: "npm", name: "lint", license: "GPL-3.0", dev: true},                // dev tool
		{ecosystem: "npm", name: "lint", license: "GPL-3.0"},                           // shipped
		{ecosystem: "go", name: "lint", license: "GPL-3.0"},                            // linked
	}
	if n := p.judge(deps, io.Discard); n != 5 {
		t.Errorf("failing = %d, want 5", n)
	}
	for name, bad := range map[string]string{
		"no approval":       "{ecosystem: go, package: a, version: any, license: X, reason: r}",
		"no version":        "{ecosystem: npm, package: a, license: X, reason: r, approval: u}",
		"npm at any":        "{ecosystem: npm, package: a, version: any, license: X, reason: r, approval: u}",
		"go with a version": "{ecosystem: go, package: a, version: v1.0.0, license: X, reason: r, approval: u}",
	} {
		if _, err := loadPolicy([]byte("allow: [MIT]\nexceptions: [" + bad + "]\n")); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The approved BlueOak-1.0.0 exceptions cover exactly two development packages.
func TestRepositoryBlueOakExceptions(t *testing.T) {
	p := repositoryPolicy(t)
	blue := func(name, version string, dev bool) dependency {
		return dependency{ecosystem: "npm", name: name, version: version, license: "BlueOak-1.0.0", dev: dev}
	}
	ok := []dependency{blue("minimatch", "11.0.10", true), blue("@isaacs/nonrecursive-glob-match", "1.1.0", true)}
	if n := p.judge(ok, io.Discard); n != 0 {
		t.Errorf("approved packages: failing = %d", n)
	}
	bad := []dependency{
		blue("minimatch", "11.0.11", true), blue("minimatch", "11.0.10", false),
		blue("@isaacs/nonrecursive-glob-match", "1.1.0", false), blue("other", "1.0.0", true),
	}
	if n := p.judge(bad, io.Discard); n != len(bad) {
		t.Errorf("unapproved packages: failing = %d, want %d", n, len(bad))
	}
}

func TestNPMDependencies(t *testing.T) {
	lock := []byte(`{"packages":{"":{"name":"web"},
	 "node_modules/a":{"version":"1.0.0"},
	 "node_modules/b/node_modules/@s/c":{"version":"2.0.0","dev":true},
	 "node_modules/win":{"version":"1.0.0","dev":true,"optional":true,"license":"MIT"}}}`)
	deps, err := npmDependencies(lock, []byte(`{"a@1.0.0":{"licenses":"MIT"},"@s/c@2.0.0":{"licenses":["MIT","GPL-3.0"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if n := repositoryPolicy(t).judge(deps, &out); n != 1 || !strings.Contains(out.String(), "@s/c 2.0.0 (dev)") {
		t.Errorf("failing = %d:\n%s", n, out.String())
	}
	if _, err := npmDependencies(lock, []byte(`{"a@1.0.0":{"licenses":"MIT"}}`)); err == nil {
		t.Error("unreported package accepted")
	}
}

func TestGoDependencies(t *testing.T) {
	deps, err := goDependencies(strings.NewReader("a,u,MIT\nb,u,Unknown\n"))
	if err != nil {
		t.Fatal(err)
	}
	if n := repositoryPolicy(t).judge(deps, io.Discard); n != 1 {
		t.Errorf("failing = %d, want 1", n)
	}
	if _, err := goDependencies(strings.NewReader("")); err == nil {
		t.Error("empty report accepted")
	}
}
