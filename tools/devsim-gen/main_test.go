package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anhtn1980/opennetmanager/tools/devsim-gen/gen"
)

func TestParseMiB(t *testing.T) {
	for in, want := range map[string]float64{
		"152.5MiB / 15.6GiB": 152.5, "1.5GiB / 15.6GiB": 1536, "512KiB / 1GiB": 0.5, "0B / 0B": 0,
	} {
		if got, ok := parseMiB(in); !ok || got != want {
			t.Errorf("parseMiB(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
	if _, ok := parseMiB("--"); ok {
		t.Error("parseMiB accepted --")
	}
}

func TestAnswerCounter(t *testing.T) {
	var out bytes.Buffer
	c := &answerCounter{out: &out, seen: map[string]bool{}}
	lines := []string{
		"ok   192.0.2.1 core-1             v2c community test-community: sysDescr, sysObjectID, sysName and 9 IF-MIB values\n",
		"ok   192.0.2.1 core-1             v3 auth_priv user test-user-tiers: sysDescr, sysObjectID, sysName and 9 IF-MIB values\n",
		"ok   192.0.2.2 core-2             v3 auth_priv user test-user-tiers: sysDescr, sysObjec",
		"tID, sysName and 9 IF-MIB values\nok   192.0.2.2 core-2             refuses a wrong community\n",
		"ok   192.0.2.11 dist-1             v3 auth_priv user test-user-tiers: sysDescr, sysObjectID, sysName and 9 IF-MIB values",
	}
	for _, l := range lines {
		if _, err := c.Write([]byte(l)); err != nil {
			t.Fatal(err)
		}
	}
	c.flush()
	if len(c.seen) != 3 || !c.seen["192.0.2.11"] {
		t.Fatalf("seen %v", c.seen)
	}
	if out.String() != strings.Join(lines, "") {
		t.Fatal("output was not passed through")
	}
}

func TestVerify(t *testing.T) {
	if err := os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	var out bytes.Buffer
	if err := generate("curated", dir, gen.DefaultSeed, 0, &out); err != nil {
		t.Fatal(err)
	}
	tier := filepath.Join(dir, "tier-s")
	if err := verify(tier, len(gen.Curated), false, &out); err != nil {
		t.Fatal(err)
	}
	if err := verify(tier, gen.TierSDevices, false, &out); err == nil {
		t.Error("verify accepted the wrong number of fixtures")
	}
	if err := verify(tier, 0, true, &out); err == nil || !strings.Contains(err.Error(), "LLDP neighbour") {
		t.Errorf("verify accepted LLDP neighbours outside the set: %v", err)
	}
	// Two fixtures with one sysName.
	rec := filepath.Join(tier, "core-1", "snmp", "device.snmprec")
	data, err := os.ReadFile(rec)
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte("1.3.6.1.2.1.1.5.0|4|core-1.lab.example.net\n"), []byte("1.3.6.1.2.1.1.5.0|4|dist-1.lab.example.net\n"), 1)
	if err := os.WriteFile(rec, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := verify(tier, 0, false, &out); err == nil || !strings.Contains(err.Error(), "sysName") {
		t.Errorf("verify accepted a repeated sysName: %v", err)
	}
}
