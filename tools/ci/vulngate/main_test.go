package main

import (
	"io"
	"os"
	"strings"
	"testing"
)

const govuln = `
{"config":{}}
{"osv":{"id":"GO-1","aliases":["GHSA-a"]}}
{"finding":{"osv":"GO-1","trace":[{"module":"m/moderate","function":"F"}]}}
{"osv":{"id":"GO-2"}}
{"finding":{"osv":"GO-2","trace":[{"module":"m/called"}]}}
{"finding":{"osv":"GO-2","trace":[{"module":"m/called","function":"F"}]}}
{"osv":{"id":"GO-3"}}
{"finding":{"osv":"GO-3","trace":[{"module":"m/uncalled"}]}}
`

const osv = `{"results":[{"packages":[
 {"package":{"name":"m/moderate"},"groups":[{"ids":["GO-1","GHSA-a"],"max_severity":"5.3"}],
  "vulnerabilities":[{"id":"GHSA-a","database_specific":{"severity":"MODERATE"}}]},
 {"package":{"name":"m/called"},"groups":[{"ids":["GO-2"],"max_severity":""}],"vulnerabilities":[{"id":"GO-2"}]},
 {"package":{"name":"m/uncalled"},"groups":[{"ids":["GO-3"]}],"vulnerabilities":[{"id":"GO-3"}]},
 {"package":{"name":"high"},"groups":[{"ids":["GHSA-b"],"max_severity":"7.0"}],"vulnerabilities":[]},
 {"package":{"name":"labelled"},"groups":[{"ids":["GHSA-c"],"max_severity":"6.9"}],
  "vulnerabilities":[{"id":"GHSA-c","database_specific":{"severity":"CRITICAL"}}]},
 {"package":{"name":"malicious"},"groups":[{"ids":["MAL-1"]}],"vulnerabilities":[{"id":"MAL-1"}]}
]}]}`

func load(t *testing.T) *report {
	t.Helper()
	var r report
	if err := r.readGovulncheck(strings.NewReader(govuln)); err != nil {
		t.Fatal(err)
	}
	if err := r.readOSV(strings.NewReader(osv)); err != nil {
		t.Fatal(err)
	}
	return &r
}

func TestVerdicts(t *testing.T) {
	r := load(t)
	want := map[string]bool{
		"m/moderate": false, "m/called": true, "m/uncalled": false,
		"high": true, "labelled": true, "malicious": true,
	}
	if len(r.findings) != len(want) {
		t.Fatalf("findings = %d, want %d (reports not merged?)", len(r.findings), len(want))
	}
	for _, f := range r.findings {
		if got, why := f.blocking(); got != want[f.pkg] {
			t.Errorf("%s: blocking = %v (%s)", f.pkg, got, why)
		}
	}
	if n := r.judge(nil, io.Discard); n != 4 {
		t.Errorf("failing = %d, want 4", n)
	}
}

func TestExceptions(t *testing.T) {
	doc := "exceptions:\n- {id: GHSA-b, package: high, reason: r, expires: 2030-01-31}\n" +
		"- {id: MAL-1, package: other, reason: r, expires: 2030-01-31}\n"
	ex, err := loadExceptions([]byte(doc), "2030-01-31")
	if err != nil {
		t.Fatal(err)
	}
	if n := load(t).judge(ex, io.Discard); n != 3 {
		t.Errorf("failing = %d, want 3 (an exception covers only its own package)", n)
	}
	for name, bad := range map[string]string{
		"expired":       doc,
		"no reason":     "exceptions:\n- {id: X, package: p, expires: 2031-01-01}\n",
		"no expiry":     "exceptions:\n- {id: X, package: p, reason: r}\n",
		"no package":    "exceptions:\n- {id: X, reason: r, expires: 2031-01-01}\n",
		"unknown field": "exceptions: []\nignore: all\n",
	} {
		if _, err := loadExceptions([]byte(bad), "2030-02-01"); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestRepositoryExceptionsFile(t *testing.T) {
	data, err := os.ReadFile("../vuln-exceptions.yaml")
	if err != nil {
		t.Fatal(err)
	}
	// Expiry is enforced by the scan itself, not by the unit tests.
	if _, err := loadExceptions(data, "0000-00-00"); err != nil {
		t.Fatal(err)
	}
}

func TestRejectsForeignInput(t *testing.T) {
	var r report
	if r.readGovulncheck(strings.NewReader("")) == nil || r.readOSV(strings.NewReader("{}")) == nil {
		t.Error("empty reports accepted")
	}
}
