package main

import (
	"slices"
	"testing"
)

func TestMissing(t *testing.T) {
	all := func(string) bool { return true }
	ok := []string{"go.mod", "go.sum", "tools/apigen/package.json", "tools/apigen/package-lock.json"}
	if got := missing(ok, all); len(got) != 0 {
		t.Errorf("complete tree: %v", got)
	}
	bad := []string{"go.mod", "web/package.json", "tools/x/go.mod"}
	want := []string{"go.sum", "tools/apigen/package-lock.json", "web/package-lock.json", "tools/x/go.sum"}
	if got := missing(bad, all); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	none := func(string) bool { return false }
	if got := missing(append(ok, "tools/y/go.mod"), none); len(got) != 0 {
		t.Errorf("module without requirements: %v", got)
	}
}
