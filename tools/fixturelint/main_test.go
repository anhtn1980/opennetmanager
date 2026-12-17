package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	if err := os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"testdata", "tools/devsim/testdata"}, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "fixturelint: ok") {
		t.Fatal(out.String())
	}
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/notes.txt", []byte("router at 10.0.0.1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := run([]string{dir}, &out); err == nil || !strings.Contains(out.String(), "notes.txt:1: address 10.0.0.1") {
		t.Fatalf("err %v, output %s", err, out.String())
	}
	if err := run(nil, &out); err == nil {
		t.Fatal("no directory accepted")
	}
}
