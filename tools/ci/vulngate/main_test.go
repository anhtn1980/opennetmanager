package main

import (
	"io"
	"os"
	"strings"
	"testing"
	"time"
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
		"m/moderate": false, "m/called": true, "m/uncalled": true,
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
	if n := r.judge(nil, io.Discard); n != 5 {
		t.Errorf("failing = %d, want 5", n)
	}
}

// An advisory without a severity rating fails even when govulncheck evaluated it
// and found no call: only an exception lets it pass.
func TestUnratedUncalledGoAdvisoryFails(t *testing.T) {
	var r report
	in := `{"config":{}}
{"osv":{"id":"GO-9"}}
{"finding":{"osv":"GO-9","trace":[{"module":"m/uncalled"}]}}`
	if err := r.readGovulncheck(strings.NewReader(in)); err != nil {
		t.Fatal(err)
	}
	if n := r.judge(nil, io.Discard); n != 1 {
		t.Errorf("failing = %d, want 1", n)
	}
	if n := r.judge([]exception{{ID: "GO-9", Package: "m/uncalled"}}, io.Discard); n != 0 {
		t.Errorf("failing with an exception = %d, want 0", n)
	}
}

func day(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestExceptions(t *testing.T) {
	doc := "exceptions:\n- {id: GHSA-b, package: high, reason: r, approval: a, expires: 2030-01-31}\n" +
		"- {id: MAL-1, package: other, reason: r, approval: a, expires: 2030-01-31}\n"
	ex, err := loadExceptions([]byte(doc), day(t, "2030-01-31"))
	if err != nil {
		t.Fatal(err)
	}
	if n := load(t).judge(ex, io.Discard); n != 4 {
		t.Errorf("failing = %d, want 4 (an exception covers only its own package)", n)
	}
	if _, err := loadExceptions([]byte(doc), day(t, "2029-11-02")); err != nil {
		t.Errorf("90 days ahead: %v", err)
	}
	for name, today := range map[string]string{"expired": "2030-02-01", "91 days ahead": "2029-11-01"} {
		if _, err := loadExceptions([]byte(doc), day(t, today)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for name, bad := range map[string]string{
		"no reason":     "exceptions:\n- {id: X, package: p, approval: a, expires: 2030-03-01}\n",
		"no approval":   "exceptions:\n- {id: X, package: p, reason: r, expires: 2030-03-01}\n",
		"no expiry":     "exceptions:\n- {id: X, package: p, reason: r, approval: a}\n",
		"no package":    "exceptions:\n- {id: X, reason: r, approval: a, expires: 2030-03-01}\n",
		"unknown field": "exceptions: []\nignore: all\n",
	} {
		if _, err := loadExceptions([]byte(bad), day(t, "2030-02-01")); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestRepositoryExceptionsFile(t *testing.T) {
	data, err := os.ReadFile("../vuln-exceptions.yaml")
	if err != nil {
		t.Fatal(err)
	}
	// The dates are checked by the scan itself, not by the unit tests.
	if _, err := parseExceptions(data); err != nil {
		t.Fatal(err)
	}
}

func TestRejectsForeignInput(t *testing.T) {
	var r report
	if r.readGovulncheck(strings.NewReader("")) == nil || r.readOSV(strings.NewReader("{}")) == nil {
		t.Error("empty reports accepted")
	}
}
