package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// checkPermissions fails unless the enumeration in the Spectral ruleset equals
// the keys of x-onm-permission-catalogue (SPEC-005 §4.6, SEC-010).
func checkPermissions(root string) error {
	var spec struct {
		Catalogue map[string]yaml.Node `yaml:"x-onm-permission-catalogue"`
	}
	if err := readYAML(filepath.Join(root, specPath), &spec); err != nil {
		return err
	}
	ruleset, err := os.ReadFile(filepath.Join(root, spectralPath))
	if err != nil {
		return err
	}
	listed, err := rulesetPermissions(string(ruleset))
	if err != nil {
		return fmt.Errorf("%s: %w", spectralPath, err)
	}
	var catalogue []string
	for k := range spec.Catalogue {
		catalogue = append(catalogue, k)
	}
	if err := sameSet(catalogue, listed); err != nil {
		return err
	}
	fmt.Printf("permissions: %d entries, ruleset equals catalogue\n", len(catalogue))
	return nil
}

const permissionRule = "onm-operation-permission"

// rulesetPermissions returns the enumeration of the permission rule. It parses
// only that rule's block: another description in the ruleset is a plain scalar
// containing ": ", which Spectral's lenient parser accepts and a strict YAML
// parser rejects.
func rulesetPermissions(ruleset string) ([]string, error) {
	var block []string
	for _, line := range strings.Split(strings.ReplaceAll(ruleset, "\r\n", "\n"), "\n") {
		switch {
		case line == "  "+permissionRule+":":
			block = append(block, line)
		case block == nil:
		case strings.TrimSpace(line) == "" || strings.HasPrefix(line, "    "):
			block = append(block, line)
		default:
			return enumeration(strings.Join(block, "\n"))
		}
	}
	if block == nil {
		return nil, fmt.Errorf("rule %s not found", permissionRule)
	}
	return enumeration(strings.Join(block, "\n"))
}

func enumeration(block string) ([]string, error) {
	var rules map[string]struct {
		Then []struct {
			Function string `yaml:"function"`
			Options  struct {
				Values []string `yaml:"values"`
			} `yaml:"functionOptions"`
		} `yaml:"then"`
	}
	if err := yaml.Unmarshal([]byte(block), &rules); err != nil {
		return nil, err
	}
	for _, then := range rules[permissionRule].Then {
		if then.Function == "enumeration" {
			return then.Options.Values, nil
		}
	}
	return nil, fmt.Errorf("rule %s has no enumeration", permissionRule)
}

func sameSet(catalogue, listed []string) error {
	if len(catalogue) == 0 || len(listed) == 0 {
		return fmt.Errorf("permission list is empty (catalogue %d, ruleset %d)", len(catalogue), len(listed))
	}
	var missing, extra []string
	for _, p := range catalogue {
		if !slices.Contains(listed, p) {
			missing = append(missing, p)
		}
	}
	for _, p := range listed {
		if !slices.Contains(catalogue, p) {
			extra = append(extra, p)
		}
	}
	slices.Sort(missing)
	slices.Sort(extra)
	if len(missing)+len(extra) > 0 {
		return fmt.Errorf("permission lists differ: missing from ruleset %v, not in catalogue %v", missing, extra)
	}
	return nil
}

func readYAML(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := yaml.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
