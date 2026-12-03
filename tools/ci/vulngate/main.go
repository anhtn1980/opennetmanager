// Command vulngate decides whether the output of govulncheck and osv-scanner
// fails the build (SPEC-004 SEC-080). The two reports are merged by
// vulnerability ID and alias. A finding fails when
//
//   - it is rated high or critical (CVSS >= 7.0, or labelled so), or
//   - it has no severity rating (the Go vulnerability database publishes none),
//     whether or not our code calls it: it may well be high,
//
// unless an unexpired entry in the exceptions file covers it. An entry needs an
// approval and may not expire more than 90 days ahead.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	highScore = 7.0
	// maxExceptionDays caps how far ahead an exception may expire.
	maxExceptionDays = 90
)

type finding struct {
	ids       []string
	pkg       string
	score     float64 // highest CVSS score; negative when unrated
	label     string  // highest textual severity
	evaluated bool    // govulncheck analysed it
	called    bool    // govulncheck found a call to a vulnerable symbol
}

type exception struct {
	ID       string `yaml:"id"`
	Package  string `yaml:"package"`
	Reason   string `yaml:"reason"`
	Approval string `yaml:"approval"` // who accepted the finding, and where
	Expires  string `yaml:"expires"`  // YYYY-MM-DD, last valid day
}

type report struct{ findings []*finding }

// add merges f into the finding of the same package that shares an ID.
func (r *report) add(f finding) {
	for _, g := range r.findings {
		if g.pkg != f.pkg || !slices.ContainsFunc(f.ids, func(id string) bool { return slices.Contains(g.ids, id) }) {
			continue
		}
		for _, id := range f.ids {
			if !slices.Contains(g.ids, id) {
				g.ids = append(g.ids, id)
			}
		}
		g.score = max(g.score, f.score)
		g.label = worse(g.label, f.label)
		g.evaluated = g.evaluated || f.evaluated
		g.called = g.called || f.called
		return
	}
	r.findings = append(r.findings, &f)
}

func worse(a, b string) string {
	rank := []string{"", "LOW", "MODERATE", "MEDIUM", "HIGH", "CRITICAL"}
	if slices.Index(rank, b) > slices.Index(rank, a) {
		return b
	}
	return a
}

// readGovulncheck reads the JSON message stream of `govulncheck -format json`.
func (r *report) readGovulncheck(in io.Reader) error {
	type message struct {
		Config *struct{} `json:"config"`
		OSV    *struct {
			ID      string   `json:"id"`
			Aliases []string `json:"aliases"`
		} `json:"osv"`
		Finding *struct {
			OSV   string `json:"osv"`
			Trace []struct {
				Module   string `json:"module"`
				Function string `json:"function"`
			} `json:"trace"`
		} `json:"finding"`
	}
	aliases := map[string][]string{}
	dec := json.NewDecoder(in)
	configured := false
	for {
		var m message
		if err := dec.Decode(&m); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return err
		}
		configured = configured || m.Config != nil
		if m.OSV != nil {
			aliases[m.OSV.ID] = m.OSV.Aliases
		}
		if f := m.Finding; f != nil && len(f.Trace) > 0 {
			r.add(finding{
				ids: append([]string{f.OSV}, aliases[f.OSV]...), pkg: f.Trace[0].Module,
				score: -1, evaluated: true, called: f.Trace[0].Function != "",
			})
		}
	}
	if !configured {
		return errors.New("not a govulncheck JSON report")
	}
	return nil
}

// readOSV reads `osv-scanner --format json`.
func (r *report) readOSV(in io.Reader) error {
	var doc struct {
		Results []struct {
			Packages []struct {
				Package struct {
					Name string `json:"name"`
				} `json:"package"`
				Groups []struct {
					IDs         []string `json:"ids"`
					Aliases     []string `json:"aliases"`
					MaxSeverity string   `json:"max_severity"`
				} `json:"groups"`
				Vulnerabilities []struct {
					ID       string `json:"id"`
					Database struct {
						Severity string `json:"severity"`
					} `json:"database_specific"`
				} `json:"vulnerabilities"`
			} `json:"packages"`
		} `json:"results"`
	}
	if err := json.NewDecoder(in).Decode(&doc); err != nil {
		return err
	}
	if doc.Results == nil {
		return errors.New("not an osv-scanner JSON report")
	}
	for _, res := range doc.Results {
		for _, p := range res.Packages {
			for _, g := range p.Groups {
				f := finding{ids: slices.Concat(g.IDs, g.Aliases), pkg: p.Package.Name, score: -1}
				if s, err := strconv.ParseFloat(g.MaxSeverity, 64); err == nil {
					f.score = s
				}
				for _, v := range p.Vulnerabilities {
					if slices.Contains(f.ids, v.ID) {
						f.label = worse(f.label, strings.ToUpper(v.Database.Severity))
					}
				}
				slices.Sort(f.ids)
				f.ids = slices.Compact(f.ids)
				r.add(f)
			}
		}
	}
	return nil
}

func (f *finding) blocking() (bool, string) {
	switch {
	case f.score >= highScore || f.label == "HIGH" || f.label == "CRITICAL":
		return true, "high or critical"
	case f.score >= 0 || f.label != "":
		return false, "rated below high"
	case f.called:
		return true, "unrated, called by our code"
	case f.evaluated:
		return true, "unrated, not called by our code"
	default:
		return true, "unrated, reachability unknown"
	}
}

// parseExceptions reads the exceptions file and checks that every entry is
// complete.
func parseExceptions(data []byte) ([]exception, error) {
	var doc struct {
		Exceptions []exception `yaml:"exceptions"`
	}
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	for _, e := range doc.Exceptions {
		if e.ID == "" || e.Package == "" || strings.TrimSpace(e.Reason) == "" || strings.TrimSpace(e.Approval) == "" {
			return nil, fmt.Errorf("exception %q needs id, package, reason and approval", e.ID)
		}
		if _, err := time.Parse(time.DateOnly, e.Expires); err != nil {
			return nil, fmt.Errorf("exception %s needs expires: YYYY-MM-DD", e.ID)
		}
	}
	return doc.Exceptions, nil
}

// loadExceptions additionally checks the expiry dates against today (UTC).
func loadExceptions(data []byte, today time.Time) ([]exception, error) {
	exceptions, err := parseExceptions(data)
	if err != nil {
		return nil, err
	}
	first := today.Format(time.DateOnly)
	last := today.AddDate(0, 0, maxExceptionDays).Format(time.DateOnly)
	for _, e := range exceptions {
		if e.Expires < first {
			return nil, fmt.Errorf("exception %s expired on %s: fix the finding or renew it with review", e.ID, e.Expires)
		}
		if e.Expires > last {
			return nil, fmt.Errorf("exception %s expires on %s, more than %d days ahead", e.ID, e.Expires, maxExceptionDays)
		}
	}
	return exceptions, nil
}

// judge prints every finding and returns the number that fail the build.
func (r *report) judge(exceptions []exception, w io.Writer) int {
	sort.Slice(r.findings, func(i, j int) bool {
		a, b := r.findings[i], r.findings[j]
		return a.pkg+strings.Join(a.ids, ",") < b.pkg+strings.Join(b.ids, ",")
	})
	failed := 0
	for _, f := range r.findings {
		block, why := f.blocking()
		verdict := "warn"
		if block {
			verdict = "FAIL"
			for _, e := range exceptions {
				if e.Package == f.pkg && slices.Contains(f.ids, e.ID) {
					verdict, why = "excepted", fmt.Sprintf("until %s: %s", e.Expires, e.Reason)
					block = false
					break
				}
			}
		}
		if block {
			failed++
		}
		score := "-"
		if f.score >= 0 {
			score = strconv.FormatFloat(f.score, 'f', 1, 64)
		}
		fmt.Fprintf(w, "%-8s %s %s cvss=%s %s (%s)\n", verdict, f.pkg, strings.Join(f.ids, ","), score, f.label, why)
	}
	fmt.Fprintf(w, "%d finding(s), %d failing\n", len(r.findings), failed)
	return failed
}

func run(exceptionsPath string, osvFiles, govulnFiles []string) error {
	data, err := os.ReadFile(exceptionsPath)
	if err != nil {
		return err
	}
	exceptions, err := loadExceptions(data, time.Now().UTC())
	if err != nil {
		return err
	}
	if len(osvFiles) == 0 || len(govulnFiles) == 0 {
		return errors.New("both an osv-scanner and a govulncheck report are required")
	}
	var r report
	read := func(file string, parse func(io.Reader) error) error {
		f, err := os.Open(file)
		if err != nil {
			return err
		}
		defer f.Close()
		if err := parse(f); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		return nil
	}
	for _, f := range govulnFiles {
		if err := read(f, r.readGovulncheck); err != nil {
			return err
		}
	}
	for _, f := range osvFiles {
		if err := read(f, r.readOSV); err != nil {
			return err
		}
	}
	if n := r.judge(exceptions, os.Stdout); n > 0 {
		return fmt.Errorf("%d vulnerability finding(s) block the build", n)
	}
	return nil
}

func main() {
	exceptions := flag.String("exceptions", "tools/ci/vuln-exceptions.yaml", "exceptions file")
	var osv, govuln []string
	flag.Func("osv", "osv-scanner JSON report (repeatable)", func(s string) error { osv = append(osv, s); return nil })
	flag.Func("govulncheck", "govulncheck JSON report (repeatable)", func(s string) error { govuln = append(govuln, s); return nil })
	flag.Parse()
	if flag.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "vulngate: unexpected arguments:", flag.Args())
		os.Exit(2)
	}
	if err := run(*exceptions, osv, govuln); err != nil {
		fmt.Fprintln(os.Stderr, "vulngate:", err)
		os.Exit(1)
	}
}
