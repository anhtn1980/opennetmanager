package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Rules is the content of rules.yaml.
type Rules struct {
	Modules     []Module            `yaml:"modules"`
	Shared      []string            `yaml:"shared"`
	Delivery    []string            `yaml:"delivery"`
	Composition map[string][]string `yaml:"composition"`
	Database    struct {
		Imports []string `yaml:"imports"`
		Allow   []string `yaml:"allow"`
	} `yaml:"database"`
}

// Module is one directory below internal/.
type Module struct {
	Name   string `yaml:"name"`
	Domain bool   `yaml:"domain"`
}

func loadRules(path string) (*Rules, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	r, err := parseRules(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return r, nil
}

// parseRules rejects unknown keys and empty lists, so that a typing mistake
// cannot silently switch a rule off.
func parseRules(data []byte) (*Rules, error) {
	var r Rules
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&r); err != nil {
		return nil, err
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, errors.New("expected exactly one YAML document")
	}
	for _, list := range []struct {
		key string
		n   int
	}{
		{"modules", len(r.Modules)},
		{"shared", len(r.Shared)},
		{"delivery", len(r.Delivery)},
		{"database.imports", len(r.Database.Imports)},
		{"database.allow", len(r.Database.Allow)},
	} {
		if list.n == 0 {
			return nil, fmt.Errorf("%s must not be empty", list.key)
		}
	}
	seen := map[string]bool{}
	for _, m := range r.Modules {
		if m.Name == "" || strings.Contains(m.Name, "/") {
			return nil, fmt.Errorf("modules: %q is not a directory name", m.Name)
		}
		if seen[m.Name] {
			return nil, fmt.Errorf("modules: %q is listed twice", m.Name)
		}
		seen[m.Name] = true
	}
	return &r, nil
}

// domain reports whether R4 applies to the module. Unlisted modules are domain
// modules.
func (r *Rules) domain(name string) bool {
	i := slices.IndexFunc(r.Modules, func(m Module) bool { return m.Name == name })
	return i < 0 || r.Modules[i].Domain
}

// match reports whether the slash-separated path matches the pattern, in which
// a "**" segment stands for zero or more segments.
func match(pattern, path string) bool {
	return matchSegments(strings.Split(pattern, "/"), strings.Split(path, "/"))
}

func matchSegments(pattern, path []string) bool {
	if len(pattern) == 0 {
		return len(path) == 0
	}
	if pattern[0] == "**" {
		for i := 0; i <= len(path); i++ {
			if matchSegments(pattern[1:], path[i:]) {
				return true
			}
		}
		return false
	}
	return len(path) > 0 && pattern[0] == path[0] && matchSegments(pattern[1:], path[1:])
}

func matchAny(patterns []string, path string) bool {
	return slices.ContainsFunc(patterns, func(p string) bool { return match(p, path) })
}

// moduleOf returns the module name of a module-relative package directory, or
// "" for packages outside internal/.
func moduleOf(dir string) string {
	rest, ok := strings.CutPrefix(dir, "internal/")
	if !ok {
		return ""
	}
	name, _, _ := strings.Cut(rest, "/")
	return name
}

// Violation is one forbidden import.
type Violation struct {
	Rule   string
	File   string // relative to the module root
	Line   int
	Import string
	Advice string
}

func (v Violation) String() string {
	return fmt.Sprintf("%s: %s:%d imports %q: %s", v.Rule, v.File, v.Line, v.Import, v.Advice)
}

// check applies the rules to one import. dir is the module-relative directory of
// the importing package and imp the import path; local is the imported
// package's module-relative directory, or "" for imports from other modules.
func (r *Rules) check(dir, file, imp, local string) []Violation {
	var found []Violation
	add := func(rule, format string, args ...any) {
		found = append(found, Violation{Rule: rule, Import: imp, Advice: fmt.Sprintf(format, args...)})
	}
	from := moduleOf(dir)
	permittedWiring := r.Composition[file]

	if to := moduleOf(local); to != "" && to != from && local != "internal/"+to && !matchAny(r.Shared, local) && !slices.Contains(permittedWiring, local) {
		add("R1", "a non-root package of module %q; import the module root internal/%s instead (or a shared package: %s)",
			to, to, strings.Join(r.Shared, ", "))
	}

	if match("internal/api/handlers/**", dir) && local != "" && slices.Contains(strings.Split(local, "/"), "store") {
		add("R2", "API handlers must not import store packages; call a service of the module root package instead")
	}

	inside := match("internal/**", dir)
	switch {
	case inside && (match("sdk/**", local) || match("plugins/**", local) || match("tools/**", local)):
		add("R3", "internal/** must not import sdk/**, plugins/** or tools/**; keep the shared code in an internal/ package instead")
	case (match("sdk/**", dir) || match("plugins/**", dir)) && match("internal/**", local):
		add("R3", "sdk/** and plugins/** must not import internal/**; use the public SDK packages (sdk/**) and the plugin protocol instead")
	}

	if from != "" && r.domain(from) && local != "" && matchAny(r.Delivery, local) {
		add("R4", "domain module %q must not import %s; declare an interface in the module and let internal/app bind it instead",
			from, strings.Join(r.Delivery, ", "))
	}

	if matchAny(r.Database.Imports, imp) && !matchAny(r.Database.Allow, dir) && !slices.Contains(permittedWiring, imp) {
		add("R5", "database drivers are allowed only in %s; call the root service of the module that owns the table instead",
			strings.Join(r.Database.Allow, ", "))
	}
	return found
}
