package sim

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/anhtn1980/opennetmanager/tools/devsim/fixture"
)

func baseline(t *testing.T) []*fixture.Fixture {
	t.Helper()
	s, err := fixture.LoadSchema("../../../schemas/simulator-fixture.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	f, err := s.LoadAll("../testdata")
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func read(t *testing.T, path ...string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(path...))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestRender(t *testing.T) {
	fixtures := baseline(t)
	// A fixture without a v3 user must not get snmpsim's default user.
	fixtures[1].Spec.Endpoints.SNMP.Users = nil
	dir := t.TempDir()
	if err := Render(fixtures, dir); err != nil {
		t.Fatal(err)
	}
	if got, want := read(t, dir, "addresses"), "192.0.2.10\n198.51.100.1\n203.0.113.20\n"; got != want {
		t.Errorf("addresses = %q", got)
	}
	args := read(t, dir, "args")
	for _, want := range []string{
		"--process-user=nobody\n",
		"--v3-engine-id\n80007ed901c000020a\n--data-dir\n/sim/engines/192.0.2.10\n--v3-user\ntest-user-switch\n" +
			"--v3-auth-proto\nSHA256\n--v3-auth-key\ntest-auth-pass\n--v3-priv-proto\nAES128\n--v3-priv-key\ntest-priv-pass\n" +
			"--agent-udpv4-endpoint\n192.0.2.10:161\n",
		"/sim/engines/198.51.100.1\n--v3-user\nonm-test-locked\n",
	} {
		if !strings.Contains(args, want) {
			t.Errorf("args lack %q:\n%s", want, args)
		}
	}
	for _, name := range []string{"self.snmprec", "test-community.snmprec"} {
		data := read(t, dir, "engines", "203.0.113.20", name)
		if strings.Count(data, "\n") != len(fixtures[2].Records) || strings.Contains(data, "\r") {
			t.Errorf("%s: wrong data", name)
		}
	}
}

func TestNetworksAreIsolatedAndLabelled(t *testing.T) {
	c := &Config{Name: "unit"}
	for i := range subnets {
		args := strings.Join(c.networkArgs(i), " ")
		for _, want := range []string{"--internal", "gateway_mode_ipv4=isolated", "--label onm.devsim=unit", subnets[i].String()} {
			if !strings.Contains(args, want) {
				t.Errorf("network %d lacks %q: %s", i, want, args)
			}
		}
	}
	for _, args := range [][]string{c.createArgs("img"), c.clientArgs("img")} {
		joined := strings.Join(args, " ")
		if strings.Contains(joined, "--publish") || strings.Contains(joined, "--privileged") || slices.Contains(args, "host") ||
			!strings.Contains(joined, "--cap-drop ALL") || !strings.Contains(joined, "--network unit-net1") {
			t.Errorf("unexpected container arguments: %s", joined)
		}
	}
}

func TestDownRemovesOnlyItsOwn(t *testing.T) {
	var removed []string
	c := &Config{Name: "unit", docker: func(_ context.Context, args ...string) (string, error) {
		name := args[len(args)-1]
		if args[1] == "rm" {
			removed = append(removed, name)
			return "", nil
		}
		switch name {
		case "unit", "unit-net1":
			return "unit", nil
		case "unit-net2":
			return "", nil // exists, but carries no label
		}
		return "", errors.New("Error response from daemon: " + name + " not found")
	}}
	err := c.Down(context.Background())
	if err == nil || !strings.Contains(err.Error(), "unit-net2 was not created by this simulator") {
		t.Errorf("error = %v", err)
	}
	if want := []string{"unit", "unit-net1"}; !slices.Equal(removed, want) {
		t.Errorf("removed %v, want %v", removed, want)
	}
}

func TestNameIsChecked(t *testing.T) {
	c := &Config{Name: "-f", docker: func(context.Context, ...string) (string, error) {
		t.Fatal("docker was called")
		return "", nil
	}}
	if err := c.Down(context.Background()); err == nil {
		t.Error("the name was accepted")
	}
}

func TestUpRefusesOldEngines(t *testing.T) {
	for version, ok := range map[string]bool{"28.0.0": true, "29.1.3": true, "27.5.1": false, "26.1.4": false, "": false} {
		var calls int
		c := &Config{Name: "unit", Schema: "../../../schemas/simulator-fixture.schema.json", Dir: "../testdata",
			Image: "no-such-directory", Out: io.Discard,
			docker: func(context.Context, ...string) (string, error) { calls++; return version, nil }}
		// With an accepted engine, Up goes on and fails at the missing image.
		err := c.Up(context.Background())
		if refused := err != nil && strings.Contains(err.Error(), "28.0 or later"); refused == ok || calls != 1 {
			t.Errorf("engine %q: error = %v after %d docker calls", version, err, calls)
		}
	}
}

func TestImageTagIgnoresLineEndings(t *testing.T) {
	tag := func(content string) string {
		dir := t.TempDir()
		if err := write(filepath.Join(dir, "Dockerfile"), content); err != nil {
			t.Fatal(err)
		}
		s, err := imageTag(dir)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if tag("a\nb\n") != tag("a\r\nb\r\n") || tag("a\n") == tag("b\n") {
		t.Error("the tag must follow the content only")
	}
}

// Output as printed by net-snmp 5.9.4 with the options of query.
const walk = `.1.3.6.1.2.1.1.1.0 "3C 73 63 72 69 70 74 3E 61 6C 65 72 74 28 27 6F
6E 6D "
.1.3.6.1.2.1.1.2.0 .1.3.6.1.4.1.32473.1.3
.1.3.6.1.2.1.31.1.1.1.18.1 ""
.1.3.6.1.2.1.31.1.1.1.18.2 "61 62 "
End of MIB
.1.3.6.1.2.1.31.1.1.1.18.2 No more variables left in this MIB View (It is past the end of the MIB tree)
`

func TestParseOutputAndMatches(t *testing.T) {
	got := parseOutput(walk)
	if len(got) != 4 {
		t.Fatalf("values = %v", got)
	}
	for _, r := range []fixture.Record{
		{OID: "1.3.6.1.2.1.1.1.0", Tag: "4", Value: "<script>alert('onm"},
		{OID: "1.3.6.1.2.1.1.2.0", Tag: "6", Value: "1.3.6.1.4.1.32473.1.3"},
		{OID: "1.3.6.1.2.1.31.1.1.1.18.1", Tag: "4", Value: ""},
		{OID: "1.3.6.1.2.1.31.1.1.1.18.2", Tag: "4x", Value: "6162"},
	} {
		if err := matches(r, got[r.OID]); err != nil {
			t.Error(err)
		}
	}
	if err := matches(fixture.Record{OID: "1", Tag: "4", Value: "ac"}, `"61 62 "`); err == nil {
		t.Error("different octets matched")
	}
	if err := matches(fixture.Record{OID: "1", Tag: "65", Value: "7"}, "8"); err == nil {
		t.Error("different numbers matched")
	}
	if err := matches(fixture.Record{OID: "1", Tag: "64x", Value: "c0000201"}, "192.0.2.1"); err != nil {
		t.Error(err)
	}
}

func TestCheckFailsWhenNothingAnswers(t *testing.T) {
	c := &Checker{Out: io.Discard, snmp: func(context.Context, string, ...string) (string, error) {
		return "", errors.New("Timeout")
	}}
	err := c.Check(context.Background(), baseline(t))
	if err == nil || !strings.Contains(err.Error(), "203.0.113.20 ap-hostile with v3 auth_priv user test-user-ap") {
		t.Errorf("error = %v", err)
	}
}

func TestCheckFailsWhenWrongCredentialsWork(t *testing.T) {
	c := &Checker{Out: io.Discard, snmp: func(context.Context, string, ...string) (string, error) { return "", nil }}
	err := c.Check(context.Background(), baseline(t))
	if err == nil || !strings.Contains(err.Error(), "a wrong community was accepted") {
		t.Errorf("error = %v", err)
	}
}

func TestDefaultRoute(t *testing.T) {
	header := "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\tMTU\n"
	local := "eth0\t000200C0\t00000000\t0001\t0\t0\t0\t00FFFFFF\t0\n"
	if defaultRoute(header + local) {
		t.Error("a subnet route is not a default route")
	}
	if !defaultRoute(header + local + "eth0\t00000000\tFE0200C0\t0003\t0\t0\t0\t00000000\t0\n") {
		t.Error("default route not found")
	}
}
