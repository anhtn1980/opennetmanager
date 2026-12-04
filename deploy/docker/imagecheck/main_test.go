package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// grype builds a report with one match of the package "example.net/lib".
func grype(vulnerability, related string) string {
	return `{"descriptor":{"name":"grype"},"distro":{"name":"debian"},"matches":[{` +
		`"vulnerability":` + vulnerability + `,"relatedVulnerabilities":[` + related + `],` +
		`"artifact":{"name":"example.net/lib"}}]}`
}

// gate converts a Grype report and returns the verdict of tools/ci/vulngate on
// it: this is the contract between the two commands.
func gate(t *testing.T, report, exceptions string) (string, bool) {
	t.Helper()
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	in := write("grype.json", report)
	out := filepath.Join(dir, "osv.json")
	if err := run([]string{"grype2osv", "-in", in, "-out", out}, io.Discard); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "run", "./tools/ci/vulngate",
		"-exceptions", write("exceptions.yaml", exceptions),
		"-govulncheck", write("govulncheck.json", `{"config":{}}`),
		"-osv", out)
	cmd.Dir = "../../.."
	log, err := cmd.CombinedOutput()
	return string(log), err == nil
}

func TestVerdict(t *testing.T) {
	const none = "exceptions: []\n"
	excepted := "exceptions:\n  - id: CVE-2000-0001\n    package: example.net/lib\n    reason: r\n    approval: a\n    expires: " +
		time.Now().UTC().AddDate(0, 0, 30).Format(time.DateOnly) + "\n"
	cases := []struct {
		name, report, exceptions, want string
		pass                           bool
	}{
		{"no matches", `{"descriptor":{"name":"grype"},"distro":{"name":"debian"},"matches":[]}`, none, "0 finding(s), 0 failing", true},
		{"high", grype(`{"id":"GHSA-test","severity":"High"}`, ""), none, "high or critical", false},
		{"critical", grype(`{"id":"GHSA-test","severity":"Critical"}`, ""), none, "high or critical", false},
		{"score only", grype(`{"id":"GHSA-test","severity":"Unknown","cvss":[{"metrics":{"baseScore":7.0}}]}`, ""), none, "high or critical", false},
		{"related is high", grype(`{"id":"GHSA-test","severity":"Low"}`, `{"id":"CVE-2000-0001","severity":"High"}`), none, "high or critical", false},
		{"medium", grype(`{"id":"GHSA-test","severity":"Medium","cvss":[{"metrics":{"baseScore":5.3}}]}`, ""), none, "rated below high", true},
		{"negligible", grype(`{"id":"CVE-2000-0002","severity":"Negligible"}`, ""), none, "rated below high", true},
		{"unrated", grype(`{"id":"GHSA-test","severity":"Unknown"}`, ""), none, "unrated", false},
		{"excepted by alias", grype(`{"id":"GHSA-test","severity":"High"}`, `{"id":"CVE-2000-0001"}`), excepted, "excepted", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			log, pass := gate(t, c.report, c.exceptions)
			if pass != c.pass || !strings.Contains(log, c.want) {
				t.Errorf("pass = %v, want %v with %q; log:\n%s", pass, c.pass, c.want, log)
			}
		})
	}
}

func TestConvertRejects(t *testing.T) {
	cases := map[string]string{
		"not json":      "",
		"other tool":    `{"results":[]}`,
		"no matches":    `{"descriptor":{"name":"grype"},"distro":{"name":"debian"}}`,
		"no distro":     `{"descriptor":{"name":"grype"},"matches":[]}`,
		"nameless pkg":  `{"descriptor":{"name":"grype"},"distro":{"name":"debian"},"matches":[{"vulnerability":{"id":"x"}}]}`,
		"nameless vuln": `{"descriptor":{"name":"grype"},"distro":{"name":"debian"},"matches":[{"artifact":{"name":"x"}}]}`,
	}
	for name, report := range cases {
		if _, err := convert(strings.NewReader(report)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestCheckSBOM(t *testing.T) {
	const doc = `{"spdxVersion":"SPDX-2.3","packages":[{"name":"stdlib"},{"name":"tzdata"}]}`
	if n, err := checkSBOM(strings.NewReader(doc), []string{"stdlib", "tzdata"}); err != nil || n != 2 {
		t.Errorf("complete SBOM: %d, %v", n, err)
	}
	if _, err := checkSBOM(strings.NewReader(doc), []string{"stdlib", "react"}); err == nil || !strings.Contains(err.Error(), "react") {
		t.Errorf("missing package: %v", err)
	}
	if _, err := checkSBOM(strings.NewReader(`{"packages":[{"name":"stdlib"}]}`), []string{"stdlib"}); err == nil {
		t.Error("accepted a document that is not SPDX")
	}
}

func TestRunRejectsBadArguments(t *testing.T) {
	for _, args := range [][]string{nil, {"other"}, {"grype2osv", "-in", "x"}, {"sbom", "-in", "x"}, {"sbom", "-in", "x", "-require", "a", "b"}} {
		if err := run(args, io.Discard); err == nil {
			t.Errorf("%q: accepted", args)
		}
	}
}
