package gen

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/anhtn1980/opennetmanager/tools/devsim/fixture"
)

const (
	schemaPath = "../../../schemas/simulator-fixture.schema.json"
	committed  = "../../../testdata/fixtures"
)

func load(t *testing.T, fixtures []Fixture) []*fixture.Fixture {
	t.Helper()
	dir := t.TempDir()
	if err := Write(dir, fixtures); err != nil {
		t.Fatal(err)
	}
	s, err := fixture.LoadSchema(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.LoadAll(dir)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func value(t *testing.T, f *fixture.Fixture, oid string) string {
	t.Helper()
	for _, r := range f.Records {
		if r.OID == oid {
			b, err := r.Bytes()
			if err != nil {
				t.Fatal(err)
			}
			return string(b)
		}
	}
	t.Fatalf("%s: no %s", f.Spec.ID, oid)
	return ""
}

func TestDeterministic(t *testing.T) {
	a, b, c := TierS(DefaultSeed), TierS(DefaultSeed), TierS(DefaultSeed+1)
	if len(a) != TierSDevices {
		t.Fatalf("%d fixtures, want %d", len(a), TierSDevices)
	}
	differs := false
	for i := range a {
		for name, data := range a[i].Files {
			if !bytes.Equal(data, b[i].Files[name]) {
				t.Fatalf("%s/%s differs between two runs with the same seed", a[i].ID, name)
			}
			if !bytes.Equal(data, c[i].Files[name]) {
				differs = true
			}
		}
	}
	if !differs {
		t.Fatal("another seed gave the same output")
	}
}

// TestTierSLayout loads all 300 fixtures with the simulator's loader and checks
// the layout: subnets, roles, vendors, unique sysNames and serial numbers.
func TestTierSLayout(t *testing.T) {
	fixtures := load(t, TierS(DefaultSeed))
	perSubnet := map[string]int{}
	names, serials, oids := map[string]bool{}, map[string]bool{}, map[string]int{}
	for _, f := range fixtures {
		for _, p := range subnets {
			if p.Contains(f.Address) {
				perSubnet[p.String()]++
			}
		}
		name := value(t, f, "1.3.6.1.2.1.1.5.0")
		serial := value(t, f, "1.3.6.1.2.1.47.1.1.1.1.11.1")
		if names[name] || serials[serial] {
			t.Fatalf("%s: sysName or serial number repeated", f.Spec.ID)
		}
		names[name], serials[serial] = true, true
		oids[f.Spec.Device.SysObjectID]++
	}
	if len(fixtures) != TierSDevices || len(perSubnet) != 3 {
		t.Fatalf("%d fixtures over %v", len(fixtures), perSubnet)
	}
	want := map[string]int{
		example + ".10.1": Cores, example + ".10.2": Distributions,
		example + ".10.3": Accesses / 2, example + ".20.1": Accesses / 2, example + ".30.1": APs,
	}
	for k, n := range want {
		if oids[k] != n {
			t.Errorf("%s: %d devices, want %d", k, oids[k], n)
		}
	}
}

// TestLinksAndEndpoints checks that every LLDP link is seen from both ends and
// that the 3,000 endpoints appear once in the access FDBs, once in the
// distribution FDBs and in the distribution neighbour tables.
func TestLinksAndEndpoints(t *testing.T) {
	l := newLab(DefaultSeed)
	links := 0
	for _, d := range l.all {
		for p, nb := range d.links {
			back, ok := nb.dev.links[nb.port]
			if !ok || back.dev != d || back.port != p {
				t.Fatalf("%s port %d -> %s port %d is not symmetric", d.id, p, nb.dev.id, nb.port)
			}
			links++
		}
	}
	if want := 2 * (1 + 2*Distributions + Accesses + APs); links != want {
		t.Fatalf("%d link ends, want %d", links, want)
	}
	count := func(devs []*device, arp bool) (map[string]int, int) {
		macs, v4 := map[string]int{}, 0
		for _, d := range devs {
			if arp {
				for _, e := range d.arp {
					macs[string(e.mac)]++
					if e.addr.Is4() {
						v4++
					}
				}
				continue
			}
			for _, e := range d.fdb {
				if e.mac[3]&0xf0 == kindEndpoint {
					macs[string(e.mac)]++
				}
			}
		}
		return macs, v4
	}
	accessFDB, _ := count(l.accesses, false)
	distFDB, _ := count(l.dists, false)
	arp, v4 := count(l.dists, true)
	if len(accessFDB) != Endpoints || len(distFDB) != Endpoints || len(arp) != Endpoints {
		t.Fatalf("endpoints: access FDB %d, distribution FDB %d, neighbour tables %d", len(accessFDB), len(distFDB), len(arp))
	}
	for mac, n := range accessFDB {
		if n != 1 || distFDB[mac] != 1 {
			t.Fatal("an endpoint is learned more than once")
		}
	}
	if v4 != len(endpointIPv4()) || v4 < 300 {
		t.Fatalf("%d IPv4 neighbour entries", v4)
	}
}

func TestSpecial(t *testing.T) {
	fixtures := load(t, Special(DefaultSeed, DefaultFDBRows))
	byID := map[string]*fixture.Fixture{}
	for _, f := range fixtures {
		byID[f.Spec.ID] = f
	}
	tier := map[string]*fixture.Fixture{}
	for _, f := range load(t, CuratedTierS(DefaultSeed)) {
		tier[f.Spec.ID] = f
	}

	h := byID[HostileID]
	var all strings.Builder
	for _, r := range h.Records {
		b, _ := r.Bytes()
		all.Write(b)
	}
	for _, s := range hostile {
		if !strings.Contains(all.String(), s) {
			t.Errorf("hostile string %q is not served", s)
		}
	}

	rows := 0
	for _, r := range byID[OversizedID].Records {
		if strings.HasPrefix(r.OID, fdbEntryO+".2.") {
			rows++
		}
	}
	if rows < DefaultFDBRows || rows <= 100_000 {
		t.Errorf("fdb-oversized has %d FDB rows", rows)
	}

	changed, orig := byID[ChangedID], tier["access-001"]
	if changed.Address != orig.Address {
		t.Error("chassis-changed must use the address of access-001")
	}
	for _, o := range []string{"1.3.6.1.2.1.1.5.0", "1.3.6.1.2.1.47.1.1.1.1.11.1"} {
		if value(t, changed, o) != value(t, orig, o) {
			t.Errorf("chassis-changed differs from access-001 in %s", o)
		}
	}
	if value(t, changed, lldpLoc+".2.0") == value(t, orig, lldpLoc+".2.0") {
		t.Error("chassis-changed has the chassis id of access-001")
	}

	rogue := byID[RogueID]
	for _, f := range TierS(DefaultSeed) {
		if strings.Contains(string(f.Files["fixture.yaml"]), "address: "+rogue.Address.String()+"\n") {
			t.Errorf("the rogue responder's address is used by %s", f.ID)
		}
	}
	if !subnets[0].Contains(rogue.Address) || strings.HasPrefix(rogue.Spec.Device.SysObjectID, example+".10") {
		t.Errorf("rogue responder: %s %s", rogue.Address, rogue.Spec.Device.SysObjectID)
	}
}

// TestCommitted fails when testdata/fixtures is not what the generator writes:
// run `make sim-fixtures-update` after changing the generator.
func TestCommitted(t *testing.T) {
	want := map[string][]byte{}
	for set, fixtures := range map[string][]Fixture{"tier-s": CuratedTierS(DefaultSeed), "special": CuratedSpecial(DefaultSeed)} {
		for _, f := range fixtures {
			for name, data := range f.Files {
				want[set+"/"+f.ID+"/"+name] = data
			}
		}
	}
	got := map[string][]byte{}
	err := filepath.WalkDir(committed, func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, err := filepath.Rel(committed, path)
		if err != nil {
			return err
		}
		got[filepath.ToSlash(rel)], err = os.ReadFile(path)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range want {
		if !bytes.Equal(got[name], data) {
			t.Errorf("%s is missing or outdated: run make sim-fixtures-update", name)
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("%s is not generated: remove it or run make sim-fixtures-update", name)
		}
	}
}

func TestWriteKeepsOtherFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "handmade"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, CuratedSpecial(DefaultSeed)); err == nil {
		t.Fatal("Write replaced a directory it did not generate")
	}
	dir = t.TempDir()
	for range 2 {
		if err := Write(dir, CuratedSpecial(DefaultSeed)); err != nil {
			t.Fatalf("rewriting generated fixtures: %v", err)
		}
	}
}
