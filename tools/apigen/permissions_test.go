package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestPermissionListsMatch(t *testing.T) {
	if err := checkPermissions(filepath.Join("..", "..")); err != nil {
		t.Fatal(err)
	}
}

func TestRulesetPermissions(t *testing.T) {
	ruleset := strings.Join([]string{
		"rules:",
		"  # comment",
		"  onm-operation-permission:",
		"    then:",
		"      - function: enumeration",
		"        functionOptions:",
		"          values: [self, public]",
		"",
		"  other:",
		"    description: broken: scalar: here",
		"",
	}, "\n")
	got, err := rulesetPermissions(ruleset)
	if err != nil || strings.Join(got, ",") != "self,public" {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := rulesetPermissions("rules:\n  other:\n    severity: error\n"); err == nil {
		t.Fatal("want error for a missing rule")
	}
}

func TestSameSet(t *testing.T) {
	if err := sameSet([]string{"a", "b"}, []string{"b", "a"}); err != nil {
		t.Fatal(err)
	}
	for name, listed := range map[string][]string{"missing": {"a"}, "extra": {"a", "b", "c"}, "empty": nil} {
		if sameSet([]string{"a", "b"}, listed) == nil {
			t.Errorf("%s: want error", name)
		}
	}
}
