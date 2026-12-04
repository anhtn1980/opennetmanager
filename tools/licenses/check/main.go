// Command check compares the output of go-licenses and license-checker with
// tools/licenses/policy.yaml (SPEC-004 SEC-080).
package main

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

type policy struct {
	Allow      []string `yaml:"allow"`
	Exceptions []struct {
		Ecosystem string `yaml:"ecosystem"`
		Package   string `yaml:"package"`
		Version   string `yaml:"version"` // exact, or "any" for Go
		License   string `yaml:"license"`
		DevOnly   bool   `yaml:"dev_only"`
		Reason    string `yaml:"reason"`
		Approval  string `yaml:"approval"`
	} `yaml:"exceptions"`
	ToolsOnly []struct {
		Name    string `yaml:"name"`
		License string `yaml:"license"`
		Reason  string `yaml:"reason"`
	} `yaml:"tools_only"`
}

func loadPolicy(data []byte) (*policy, error) {
	var p policy
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	if err := dec.Decode(&p); err != nil {
		return nil, err
	}
	if len(p.Allow) == 0 {
		return nil, errors.New("policy allows nothing")
	}
	for _, e := range p.Exceptions {
		if e.Ecosystem == "" || e.Package == "" || e.Version == "" || e.License == "" || e.Reason == "" || e.Approval == "" {
			return nil, fmt.Errorf("exception for %q needs ecosystem, package, version, license, reason and approval", e.Package)
		}
		// go-licenses reports no versions; npm exceptions name one.
		if (e.Ecosystem == "go") != (e.Version == "any") {
			return nil, fmt.Errorf(`exception for %q: version must be "any" for go and exact for npm`, e.Package)
		}
	}
	for _, t := range p.ToolsOnly {
		if t.Name == "" || t.License == "" || t.Reason == "" {
			return nil, fmt.Errorf("tools_only entry %q needs name, license and reason", t.Name)
		}
	}
	return &p, nil
}

// allowed evaluates an SPDX expression: one allowed branch of OR is enough, all
// parts of AND are needed. Anything it cannot parse (including guessed values
// such as "MIT*", and WITH clauses) is not allowed.
func (p *policy) allowed(expr string) bool {
	tokens := strings.Fields(strings.NewReplacer("(", " ( ", ")", " ) ").Replace(expr))
	pos, bad := 0, false
	peek := func() string {
		if pos < len(tokens) {
			return tokens[pos]
		}
		return ""
	}
	var or func() bool
	atom := func() bool {
		t := peek()
		pos++
		if t == "(" {
			v := or()
			bad = bad || peek() != ")"
			pos++
			return v
		}
		return slices.Contains(p.Allow, t)
	}
	and := func() bool {
		v := atom()
		for peek() == "AND" {
			pos++
			w := atom()
			v = v && w
		}
		return v
	}
	or = func() bool {
		v := and()
		for peek() == "OR" {
			pos++
			w := and()
			v = v || w
		}
		return v
	}
	v := or()
	return v && !bad && pos == len(tokens)
}

type dependency struct {
	ecosystem, name, version, license string
	dev                               bool
}

// permitted reports whether d passes, and through which rule.
func (p *policy) permitted(d dependency) (bool, string) {
	if p.allowed(d.license) {
		return true, "allow"
	}
	for _, e := range p.Exceptions {
		if e.Ecosystem == d.ecosystem && e.Package == d.name && e.License == d.license &&
			(e.Version == "any" || e.Version == d.version) && (d.dev || !e.DevOnly) {
			return true, "exception " + e.Approval
		}
	}
	if d.ecosystem == "npm" && d.dev {
		for _, t := range p.ToolsOnly {
			if t.Name == d.name && t.License == d.license {
				return true, "tools_only"
			}
		}
	}
	return false, ""
}

// goDependencies reads `go-licenses report` CSV: package, URL, licence.
func goDependencies(in io.Reader) ([]dependency, error) {
	r := csv.NewReader(in)
	r.FieldsPerRecord = 3
	records, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, errors.New("empty go-licenses report")
	}
	var out []dependency
	for _, rec := range records {
		out = append(out, dependency{ecosystem: "go", name: rec[0], license: rec[2]})
	}
	return out, nil
}

// npmDependencies joins the license-checker JSON with the lockfile. The lockfile
// says which packages are development-only and lists every package, so one that
// the checker did not see cannot slip through. Optional packages of other
// platforms are not installed and fall back to the lockfile's licence field.
func npmDependencies(lockfile, checked []byte) ([]dependency, error) {
	var lock struct {
		Packages map[string]struct {
			Name     string `json:"name"`
			Version  string `json:"version"`
			License  any    `json:"license"`
			Dev      bool   `json:"dev"`
			Optional bool   `json:"optional"`
			Link     bool   `json:"link"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(lockfile, &lock); err != nil {
		return nil, fmt.Errorf("lockfile: %w", err)
	}
	var found map[string]struct {
		Licenses any `json:"licenses"`
	}
	if err := json.Unmarshal(checked, &found); err != nil {
		return nil, fmt.Errorf("license-checker report: %w", err)
	}
	var out []dependency
	for key, e := range lock.Packages {
		if key == "" || e.Link {
			continue
		}
		name := e.Name
		if name == "" {
			name = key[strings.LastIndex(key, "node_modules/")+len("node_modules/"):]
		}
		d := dependency{ecosystem: "npm", name: name, version: e.Version, dev: e.Dev}
		if f, ok := found[name+"@"+e.Version]; ok {
			d.license = expression(f.Licenses)
		} else if e.Optional {
			d.license = expression(e.License)
		} else {
			return nil, fmt.Errorf("%s@%s is in the lockfile but license-checker did not report it", name, e.Version)
		}
		out = append(out, d)
	}
	if len(out) == 0 {
		return nil, errors.New("lockfile lists no packages")
	}
	return out, nil
}

// expression turns a licence value (string or list) into an SPDX expression. A
// list gives no relation between its entries, so all of them must be allowed.
func expression(v any) string {
	switch l := v.(type) {
	case string:
		return l
	case []any:
		var parts []string
		for _, p := range l {
			parts = append(parts, fmt.Sprint(p))
		}
		return strings.Join(parts, " AND ")
	}
	return "Unknown"
}

// judge prints the failures and returns their number.
func (p *policy) judge(deps []dependency, w io.Writer) int {
	sort.Slice(deps, func(i, j int) bool {
		return deps[i].name+deps[i].version+deps[i].license < deps[j].name+deps[j].version+deps[j].license
	})
	failed := 0
	for _, d := range deps {
		ok, rule := p.permitted(d)
		scope := ""
		if d.dev {
			scope = " (dev)"
		}
		switch {
		case !ok:
			failed++
			fmt.Fprintf(w, "FAIL %s %s %s%s: licence %q is not allowed\n", d.ecosystem, d.name, d.version, scope, d.license)
		case rule != "allow":
			fmt.Fprintf(w, "ok   %s %s %s%s: %q via %s\n", d.ecosystem, d.name, d.version, scope, d.license, rule)
		}
	}
	fmt.Fprintf(w, "%d licence record(s), %d failing\n", len(deps), failed)
	return failed
}

func run(policyPath, goReport, lockPath, npmReport string) error {
	data, err := os.ReadFile(policyPath)
	if err != nil {
		return err
	}
	p, err := loadPolicy(data)
	if err != nil {
		return fmt.Errorf("%s: %w", policyPath, err)
	}
	f, err := os.Open(goReport)
	if err != nil {
		return err
	}
	defer f.Close()
	deps, err := goDependencies(f)
	if err != nil {
		return fmt.Errorf("%s: %w", goReport, err)
	}
	if lockPath != "" || npmReport != "" {
		lock, err := os.ReadFile(lockPath)
		if err != nil {
			return err
		}
		checked, err := os.ReadFile(npmReport)
		if err != nil {
			return err
		}
		npm, err := npmDependencies(lock, checked)
		if err != nil {
			return err
		}
		deps = append(deps, npm...)
	}
	if n := p.judge(deps, os.Stdout); n > 0 {
		return fmt.Errorf("%d licence violation(s); a G1 exception goes into %s", n, policyPath)
	}
	return nil
}

func main() {
	policyPath := flag.String("policy", "tools/licenses/policy.yaml", "policy file")
	goReport := flag.String("go", "", "go-licenses CSV report")
	lock := flag.String("npm-lock", "", "package-lock.json of the npm project")
	npm := flag.String("npm", "", "license-checker JSON report of that project")
	flag.Parse()
	if flag.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "licenses: unexpected arguments:", flag.Args())
		os.Exit(2)
	}
	if err := run(*policyPath, *goReport, *lock, *npm); err != nil {
		fmt.Fprintln(os.Stderr, "licenses:", err)
		os.Exit(1)
	}
}
