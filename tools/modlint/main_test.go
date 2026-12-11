package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const fixtureModule = "example.net/fixture"

// fixture copies testdata/src into a temporary directory and makes it a module.
// The tree has no go.mod in the repository: tools that scan every go.mod must
// not treat the fixtures as a module of the project. Imports of third-party
// packages stay unresolved, which the lint does not need.
func fixture(t *testing.T) string {
	t.Helper()
	t.Setenv("GOWORK", "off")
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("testdata", "src"))); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "go.mod"), "module "+fixtureModule+"\n\ngo 1.27\n")
	return dir
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFixtures(t *testing.T) {
	const (
		pgx     = "github.com/jackc/pgx/v5"
		pgxpool = "github.com/jackc/pgx/v5/pgxpool"
		local   = fixtureModule + "/"
	)
	// Each case names one fixture file and every violation it must produce, as
	// "rule import". No violations means the file proves an allowed import.
	cases := []struct {
		name string
		file string
		want []string
	}{
		{"R1 non-root package of another module", "internal/discovery/discovery.go",
			[]string{"R1 " + local + "internal/inventory/model"}},
		{"R1 applies to test files", "internal/discovery/discovery_test.go",
			[]string{"R1 " + local + "internal/inventory/store"}},
		{"R1 applies to files excluded by build constraints", "internal/discovery/tagged.go",
			[]string{"R1 " + local + "internal/inventory/model"}},
		{"R1 applies to importers outside internal", "cmd/server/main.go",
			[]string{"R1 " + local + "internal/inventory/store"}},
		{"R1 exempts the module's own packages", "internal/inventory/service/service.go", nil},
		{"R1 exempts the shared packages", "internal/authz/authz.go", nil},
		{"R1 allows module roots", "internal/app/app.go", nil},

		{"R1 in a directory hidden by a build tag", "internal/discovery/tagonly/tagonly.go",
			[]string{"R1 " + local + "internal/inventory/model"}},
		{"R1 in a directory hidden by the operating system", "internal/discovery/osonly/os_plan9.go",
			[]string{"R1 " + local + "internal/inventory/model"}},

		{"R2 handler imports a store of another module", "internal/api/handlers/devices/devices.go",
			[]string{"R1 " + local + "internal/inventory/store", "R2 " + local + "internal/inventory/store"}},
		{"R2 handler imports a store of its own module", "internal/api/handlers/jobs/jobs.go",
			[]string{"R2 " + local + "internal/api/idempotency/store"}},
		{"R2 allows handlers to use services and API helpers", "internal/api/handlers/sites/sites.go", nil},
		{"R2 does not apply outside handlers", "internal/api/idempotency/idempotency.go", nil},

		{"R3 internal imports sdk, plugins and tools", "internal/topology/topology.go",
			[]string{"R3 " + local + "plugins/demo", "R3 " + local + "sdk/client", "R3 " + local + "tools/gen"}},
		{"R3 sdk imports internal, shared or not", "sdk/client/client.go",
			[]string{"R3 " + local + "internal/logging"}},
		{"R3 plugins import internal", "plugins/demo/demo.go",
			[]string{"R3 " + local + "internal/inventory"}},
		{"R3 allows sdk to import sdk", "sdk/helper/helper.go", nil},
		{"R3 allows tools to import shared internal packages", "tools/gen/gen.go", nil},

		{"R4 domain module imports the delivery layer", "internal/identity/identity.go", []string{
			"R4 " + local + "internal/api/gen/spec",
			"R1 " + local + "internal/api/httpx",
			"R4 " + local + "internal/api/httpx",
			"R4 " + local + "internal/app",
			"R4 " + local + "internal/httpserver",
		}},
		{"R4 treats an unlisted module as a domain module", "internal/newmodule/newmodule.go",
			[]string{"R4 " + local + "internal/httpserver"}},
		{"R4 exempts non-domain modules", "internal/httpserver/httpserver.go", nil},

		{"R5 drivers outside the allow-list", "internal/scheduler/scheduler.go",
			[]string{"R5 database/sql", "R5 database/sql/driver", "R5 " + pgx, "R5 " + pgxpool}},
		{"R5 below a store package", "internal/inventory/store/sqlc/sqlc.go", []string{"R5 " + pgx}},
		{"R5 below internal/audit", "internal/audit/export/export.go", []string{"R5 " + pgx}},
		{"R5 tagged test file outside internal", "test/e2e/e2e_test.go", []string{"R5 " + pgx}},
		{"R5 allows store packages", "internal/inventory/store/store.go", nil},
		{"R5 allows a store package inside api", "internal/api/idempotency/store/store.go", nil},
		{"R5 allows internal/platform", "internal/platform/db/db.go", nil},
		{"R5 allows packages below internal/platform", "internal/platform/db/migrate/migrate.go", nil},
		{"R5 allows internal/audit", "internal/audit/audit.go", nil},
		{"R5 allows internal/history", "internal/history/history.go", nil},

		{"fixture without imports: inventory", "internal/inventory/inventory.go", nil},
		{"fixture without imports: model", "internal/inventory/model/model.go", nil},
		{"fixture without imports: redact", "internal/redact/redact.go", nil},
		{"fixture without imports: version", "internal/version/version.go", nil},
		{"fixture without imports: spec", "internal/api/gen/spec/spec.go", nil},
		{"fixture without imports: httpx", "internal/api/httpx/httpx.go", nil},
		{"logging imports a shared package", "internal/logging/logging.go", nil},
	}

	violations, _, err := lint(fixture(t), "rules.yaml", []string{"./..."})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, v := range violations {
		got[v.File] = append(got[v.File], v.Rule+" "+v.Import)
	}

	var listed []string
	for _, c := range cases {
		listed = append(listed, c.file)
		t.Run(c.name, func(t *testing.T) {
			want, have := slices.Sorted(slices.Values(c.want)), slices.Sorted(slices.Values(got[c.file]))
			if !slices.Equal(want, have) {
				t.Errorf("%s:\n got %q\nwant %q", c.file, have, want)
			}
		})
	}

	// Every fixture file has a case, so no allowed import goes unchecked.
	var files []string
	err = fs.WalkDir(os.DirFS(filepath.Join("testdata", "src")), ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(listed)
	slices.Sort(files)
	if !slices.Equal(listed, files) {
		t.Errorf("cases and fixture files differ:\ncases %q\nfiles %q", listed, files)
	}
}

func TestRun(t *testing.T) {
	rules, err := filepath.Abs("rules.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := fixture(t)
	cases := []struct {
		name   string
		args   []string
		status int
		output []string // substrings of stdout and stderr together
	}{
		{"violation names rule, file and alternative", []string{"-C", dir, "-rules", rules, "./internal/api/handlers/jobs"}, 1, []string{
			`R2: internal/api/handlers/jobs/jobs.go:4 imports "example.net/fixture/internal/api/idempotency/store": ` +
				`API handlers must not import store packages; call a service of the module root package instead`,
			"1 violation(s) in 1 package(s) checked",
		}},
		{"R1 message", []string{"-C", dir, "-rules", rules, "./cmd/..."}, 1, []string{
			`R1: cmd/server/main.go:`, `import the module root internal/inventory instead (or a shared package: internal/platform/**`,
		}},
		{"R3, R4 and R5 messages", []string{"-C", dir, "-rules", rules, "./internal/topology", "./internal/newmodule", "./internal/audit/export"}, 1, []string{
			"R3: internal/topology/topology.go:", "keep the shared code in an internal/ package instead",
			"R4: internal/newmodule/newmodule.go:", "declare an interface in the module and let internal/app bind it instead",
			"R5: internal/audit/export/export.go:", "database drivers are allowed only in internal/**/store, internal/platform/**",
		}},
		{"a store package passes, its subpackage fails", []string{"-C", dir, "-rules", rules, "./internal/inventory/..."}, 1, []string{"R5: internal/inventory/store/sqlc/sqlc.go:"}},
		{"no violation", []string{"-C", dir, "-rules", rules, "./internal/history", "./internal/authz"}, 0, []string{"modlint: ok (2 packages)"}},
		{"pattern without packages", []string{"-C", dir, "-rules", rules, "./nothing/..."}, 2, []string{"modlint: "}},
		{"missing directory", []string{"-C", dir, "-rules", rules, "./nothing"}, 2, []string{"modlint: "}},
		{"missing rules file", []string{"-C", dir, "./..."}, 2, []string{"rules.yaml"}},
		{"unknown flag", []string{"-nope"}, 2, []string{"-nope"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out bytes.Buffer
			if status := run(c.args, &out, &out); status != c.status {
				t.Errorf("status %d, want %d; output:\n%s", status, c.status, &out)
			}
			for _, s := range c.output {
				if !strings.Contains(out.String(), s) {
					t.Errorf("output lacks %q:\n%s", s, &out)
				}
			}
		})
	}
}

// Directories the go command never builds are not searched for hidden packages.
func TestSkippedDirectories(t *testing.T) {
	rules, err := filepath.Abs("rules.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := fixture(t)
	const bad = "//go:build never\n\npackage x\n\nimport _ \"database/sql\"\n"
	for _, name := range []string{"testdata", "vendor", "_x", ".x", "nested"} {
		sub := filepath.Join(dir, "internal", "history", name)
		if err := os.MkdirAll(sub, 0o750); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(sub, "x.go"), bad)
	}
	writeFile(t, filepath.Join(dir, "internal", "history", "nested", "go.mod"), "module example.net/nested\n")
	for _, pattern := range []string{"./internal/history/...", fixtureModule + "/internal/history/..."} {
		var out bytes.Buffer
		if status := run([]string{"-C", dir, "-rules", rules, pattern}, &out, &out); status != 0 {
			t.Errorf("%s: status %d, want 0; output:\n%s", pattern, status, &out)
		}
	}
}

// A file the lint cannot parse fails the run; it is not skipped.
func TestUnparsableFile(t *testing.T) {
	rules, err := filepath.Abs("rules.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := fixture(t)
	writeFile(t, filepath.Join(dir, "internal", "history", "broken_windows.go"), "package history\n\nimport (\n")
	var out bytes.Buffer
	if status := run([]string{"-C", dir, "-rules", rules, "./internal/history"}, &out, &out); status != 2 {
		t.Errorf("status %d, want 2; output:\n%s", status, &out)
	}
}

func TestRepositoryRules(t *testing.T) {
	r, err := loadRules("rules.yaml")
	if err != nil {
		t.Fatal(err)
	}
	// The modules CARD-M1-03 requires.
	required := []string{
		"platform", "inventory", "collector", "auth", "audit", "vault", "discovery", "scheduler",
		"history", "ingest", "identity", "l2l3", "endpoints", "topology", "pluginhost", "metrics",
		"api", "authz", "httpserver", "logging", "redact", "app",
	}
	for _, name := range required {
		if !slices.ContainsFunc(r.Modules, func(m Module) bool { return m.Name == name }) {
			t.Errorf("rules.yaml does not list module %q", name)
		}
	}
	// The allow-lists are exactly those of the card; widening one needs review.
	shared := []string{"internal/platform/**", "internal/logging", "internal/redact", "internal/version", "internal/api/gen/**"}
	if !slices.Equal(r.Shared, shared) {
		t.Errorf("shared = %q, want %q", r.Shared, shared)
	}
	allow := []string{"internal/**/store", "internal/platform/**", "internal/audit", "internal/history"}
	if !slices.Equal(r.Database.Allow, allow) {
		t.Errorf("database.allow = %q, want %q", r.Database.Allow, allow)
	}
}

func TestParseRules(t *testing.T) {
	const valid = "modules: [{name: a}]\nshared: [s]\ndelivery: [d]\ndatabase: {imports: [i], allow: [a]}\n"
	if _, err := parseRules([]byte(valid)); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, yaml, err string
	}{
		{"empty", "", "EOF"},
		{"unknown key", valid + "exempt: [x]\n", "field exempt not found"},
		{"second document", valid + "---\nshared: [x]\n", "exactly one YAML document"},
		{"no modules", strings.Replace(valid, "[{name: a}]", "[]", 1), "modules must not be empty"},
		{"no shared", strings.Replace(valid, "[s]", "[]", 1), "shared must not be empty"},
		{"no delivery", strings.Replace(valid, "[d]", "[]", 1), "delivery must not be empty"},
		{"no database imports", strings.Replace(valid, "[i]", "[]", 1), "database.imports must not be empty"},
		{"no database allow-list", strings.Replace(valid, "allow: [a]", "allow: []", 1), "database.allow must not be empty"},
		{"nested module name", strings.Replace(valid, "name: a", "name: a/b", 1), "is not a directory name"},
		{"duplicate module", strings.Replace(valid, "{name: a}", "{name: a}, {name: a}", 1), "listed twice"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := parseRules([]byte(c.yaml))
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("error %v, want %q", err, c.err)
			}
		})
	}
}

func TestMatch(t *testing.T) {
	cases := []struct {
		pattern, path string
		want          bool
	}{
		{"internal/logging", "internal/logging", true},
		{"internal/logging", "internal/logging/sub", false},
		{"internal/logging", "internal/loggingx", false},
		{"internal/platform/**", "internal/platform", true},
		{"internal/platform/**", "internal/platform/db/migrate", true},
		{"internal/platform/**", "internal/platformx/db", false},
		{"internal/**/store", "internal/store", true},
		{"internal/**/store", "internal/auth/store", true},
		{"internal/**/store", "internal/api/idempotency/store", true},
		{"internal/**/store", "internal/auth/store/sqlc", false},
		{"internal/**/store", "internal/auth/restore", false},
		{"internal/**/store", "tools/store", false},
		{"github.com/jackc/pgx/**", "github.com/jackc/pgx/v5/pgconn", true},
		{"github.com/jackc/pgx/**", "github.com/jackc/pgxlisten", false},
		{"database/sql/**", "database/sql", true},
	}
	for _, c := range cases {
		if got := match(c.pattern, c.path); got != c.want {
			t.Errorf("match(%q, %q) = %v, want %v", c.pattern, c.path, got, c.want)
		}
	}
}

func TestCompositionImports(t *testing.T) {
	r, err := loadRules("rules.yaml")
	if err != nil {
		t.Fatal(err)
	}
	const pgx = "github.com/jackc/pgx/v5"
	const pool = pgx + "/pgxpool"
	const httpx = "internal/api/httpx"
	for _, tc := range []struct{ path, imp, local, want string }{
		{"internal/app/app.go", pool, "", ""},
		{"internal/app/app.go", fixtureModule + "/" + httpx, httpx, ""},
		{"internal/app/app.go", pgx, "", "R5"},
		{"internal/app/deps.go", pgx, "", ""},
		{"internal/app/deps.go", "database/sql", "", "R5"},
		{"internal/app/mount_settings.go", pool, "", "R5"},
		{"internal/app/mount_settings.go", fixtureModule + "/" + httpx, httpx, "R1"},
	} {
		got := r.check("internal/app", tc.path, tc.imp, tc.local)
		if tc.want == "" && len(got) != 0 || tc.want != "" && (len(got) != 1 || got[0].Rule != tc.want) {
			t.Errorf("%s importing %s: got %v, want %q", tc.path, tc.imp, got, tc.want)
		}
	}
}
