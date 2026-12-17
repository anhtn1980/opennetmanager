// Package gen builds synthetic simulator fixtures (SPEC-003 section 3.16) for a
// tier-S lab: 300 SNMP devices in a core, distribution, access and access point
// layout whose LLDP neighbours, FDB and ARP tables refer to each other. The
// output depends only on the seed. Everything is synthetic: documentation
// addresses, locally administered MAC addresses, example domains, vendors
// invented under the IANA example enterprise number 32473 and test-only
// credentials.
package gen

import (
	"fmt"
	"math/rand/v2"
	"net/netip"
)

// DefaultSeed is the seed of the committed fixtures and of CI.
const DefaultSeed uint64 = 1

// Layout sizes. They add up to TierSDevices.
const (
	Cores         = 2
	Distributions = 8
	Accesses      = 130
	APs           = 160
	TierSDevices  = Cores + Distributions + Accesses + APs
	Endpoints     = 3000

	accessPerDist = 17 // downlink ports 3..19 of a distribution switch
	accessPorts   = 26 // 1..22 endpoints, 23..24 access points, 25 uplink, 26 spare
	endpointPorts = 22
	uplinkPort    = 25
	userVLAN      = 10
	mgmtVLAN      = 1
)

// Shared test-only credentials of every generated fixture. snmpsim serves
// each fixture as its own engine, so sharing them is harmless.
const (
	community = "test-community"
	v3User    = "test-user-tiers"
	authPass  = "test-auth-pass"
	privPass  = "test-priv-pass"
)

type role int

const (
	core role = iota
	distribution
	access
	accessPoint
)

func (r role) String() string {
	return [...]string{"core", "distribution", "access", "access point"}[r]
}

// model is an invented product of an invented vendor.
type model struct {
	vendor, name, firmware string
	oid                    string // below 1.3.6.1.4.1.32473
	serialPrefix           string
	// portName returns the ifName of physical port n (1-based).
	portName func(n int) string
	speed    uint64 // physical port speed in Mbit/s
}

var (
	exampleCore = model{"Example Networks", "EX-C9000", "9.4.2", "10.1", "EXC",
		func(n int) string { return fmt.Sprintf("TenGigabitEthernet1/0/%d", n) }, 10000}
	exampleDist = model{"Example Networks", "EX-D5000", "7.1.0", "10.2", "EXD",
		func(n int) string { return fmt.Sprintf("TenGigabitEthernet1/0/%d", n) }, 10000}
	exampleAccess = model{"Example Networks", "EX-A2400", "3.2.1", "10.3", "EXA",
		func(n int) string { return fmt.Sprintf("GigabitEthernet1/0/%d", n) }, 1000}
	sampleAccess = model{"Sample Systems", "SS-2400P", "21.4R1", "20.1", "SSA",
		func(n int) string { return fmt.Sprintf("ge-0/0/%d", n-1) }, 1000}
	demoAP = model{"Demo Wireless", "DW-600", "8.10.3", "30.1", "DWA", nil, 1000}
)

// iface is one interface; index is its ifIndex and, for physical ports, its
// bridge port number.
type iface struct {
	index    int
	name     string
	ifType   int
	speed    uint64 // Mbit/s
	mac      []byte
	alias    string
	up       bool
	physical bool
}

// neighbour is the far end of a link, seen from a local port.
type neighbour struct {
	dev  *device
	port int
}

type fdbEntry struct {
	vlan int
	mac  []byte
	port int
}

type arpEntry struct {
	ifIndex int
	addr    netip.Addr
	mac     []byte
}

// device is one fixture before rendering.
type device struct {
	n       int // 1-based position in the layout
	id      string
	role    role
	model   model
	addr    netip.Addr
	sysName string
	serial  string
	ifaces  []*iface
	mgmtIf  int
	links   map[int]neighbour
	fdb     []fdbEntry
	arp     []arpEntry
	rng     *rand.Rand
	macKind byte // second-to-last address family byte, see deviceMAC
	desc    string
	vlans   map[int]string
}

func (d *device) chassisMAC() []byte { return deviceMAC(d.macKind, d.n, 0) }

func (d *device) port(n int) *iface { return d.ifaces[n-1] }

// MAC addresses are locally administered (02:4f:4e:...). The fourth octet
// carries the kind of address and the high bits of its number.
const (
	kindDevice   = 0x10
	kindEndpoint = 0x20
	kindChanged  = 0x30
	kindFlood    = 0x40
)

func deviceMAC(kind byte, n, ifIndex int) []byte {
	return []byte{0x02, 0x4f, 0x4e, kind | byte(n>>8), byte(n), byte(ifIndex)}
}

func endpointMAC(e int) []byte {
	return []byte{0x02, 0x4f, 0x4e, kindEndpoint | byte(e>>16), byte(e >> 8), byte(e)}
}

var subnets = [3]netip.Prefix{
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
}

func host(net, last int) netip.Addr {
	b := subnets[net].Addr().As4()
	b[3] = byte(last)
	return netip.AddrFrom4(b)
}

// Addresses of the layout (README, "Layout").
func layoutAddress(r role, i int) netip.Addr {
	switch r {
	case core:
		return host(0, i)
	case distribution:
		return host(0, 10+i)
	case access:
		if i <= 90 {
			return host(0, 20+i)
		}
		return host(1, i-90)
	default:
		if i <= 60 {
			return host(1, 100+i)
		}
		return host(2, i-60)
	}
}

// Addresses of the special fixtures. The rogue responder sits inside the
// tier-S range but on an address no device uses.
var (
	hostileAddr   = host(2, 201)
	oversizedAddr = host(2, 202)
	rogueAddr     = host(0, 200)
)

func deviceID(r role, i int) string {
	switch r {
	case core:
		return fmt.Sprintf("core-%d", i)
	case distribution:
		return fmt.Sprintf("dist-%d", i)
	case access:
		return fmt.Sprintf("access-%03d", i)
	default:
		return fmt.Sprintf("ap-%03d", i)
	}
}

// lab is the whole tier-S layout.
type lab struct {
	cores, dists, accesses, aps []*device
	all                         []*device
}

func newDevice(seed uint64, n int, r role, i int, m model) *device {
	id := deviceID(r, i)
	d := &device{
		n: n, id: id, role: r, model: m, addr: layoutAddress(r, i),
		sysName: id + ".lab.example.net",
		links:   map[int]neighbour{}, macKind: kindDevice,
		rng:   rand.New(rand.NewPCG(seed, uint64(n))),
		vlans: map[int]string{},
	}
	d.serial = fmt.Sprintf("%s%04d%04d", m.serialPrefix, n, d.rng.IntN(10000))
	return d
}

func (d *device) addPorts(count int) {
	for p := 1; p <= count; p++ {
		d.ifaces = append(d.ifaces, &iface{
			index: p, name: d.model.portName(p), ifType: 6, speed: d.model.speed,
			mac: deviceMAC(d.macKind, d.n, p), physical: true,
		})
	}
}

func (d *device) addLogical(name string, ifType int) int {
	idx := len(d.ifaces) + 1
	d.ifaces = append(d.ifaces, &iface{
		index: idx, name: name, ifType: ifType, speed: 1000,
		mac: deviceMAC(d.macKind, d.n, 0), up: true,
	})
	return idx
}

func connect(a *device, ap int, b *device, bp int) {
	a.links[ap] = neighbour{b, bp}
	b.links[bp] = neighbour{a, ap}
	pa, pb := a.port(ap), b.port(bp)
	pa.up, pb.up = true, true
	switch {
	case a.role == b.role:
		pa.alias, pb.alias = "peer "+b.id, "peer "+a.id
	case a.role > b.role: // a is further from the core
		pa.alias, pb.alias = "uplink "+b.id, "downlink "+a.id
	default:
		pa.alias, pb.alias = "downlink "+b.id, "uplink "+a.id
	}
}

// newLab builds the tier-S layout for a seed.
func newLab(seed uint64) *lab {
	l := &lab{}
	n := 0
	add := func(r role, i int, m model) *device {
		n++
		d := newDevice(seed, n, r, i, m)
		l.all = append(l.all, d)
		return d
	}
	for i := 1; i <= Cores; i++ {
		d := add(core, i, exampleCore)
		d.desc = fmt.Sprintf("Tier-S core router %d", i)
		d.addPorts(12)
		d.mgmtIf = d.addLogical("Loopback0", 24)
		l.cores = append(l.cores, d)
	}
	connect(l.cores[0], 1, l.cores[1], 1)
	for i := 1; i <= Distributions; i++ {
		d := add(distribution, i, exampleDist)
		d.desc = fmt.Sprintf("Tier-S distribution switch %d, gateway of its access switches", i)
		d.addPorts(20)
		d.mgmtIf = d.addLogical("Vlan10", 53)
		d.vlans = map[int]string{mgmtVLAN: "default", userVLAN: "users"}
		connect(d, 1, l.cores[0], 2+i)
		connect(d, 2, l.cores[1], 2+i)
		l.dists = append(l.dists, d)
	}
	for i := 1; i <= Accesses; i++ {
		m, svi := exampleAccess, "Vlan1"
		if i%2 == 0 {
			m, svi = sampleAccess, "irb-1"
		}
		d := add(access, i, m)
		dist := l.dists[(i-1)/accessPerDist]
		d.desc = fmt.Sprintf("Tier-S access switch %d, uplink to %s", i, dist.id)
		d.addPorts(accessPorts)
		d.mgmtIf = d.addLogical(svi, 53)
		d.vlans = map[int]string{mgmtVLAN: "default", userVLAN: "users"}
		connect(d, uplinkPort, dist, 3+(i-1)%accessPerDist)
		l.accesses = append(l.accesses, d)
	}
	for i := 1; i <= APs; i++ {
		d := add(accessPoint, i, demoAP)
		sw := l.accesses[(i-1)%Accesses]
		port := 24
		if i > Accesses {
			port = 23
		}
		d.desc = fmt.Sprintf("Tier-S access point %d on %s port %d", i, sw.id, port)
		for j, name := range []string{"eth0", "wlan0", "wlan1"} {
			t, speed := 6, uint64(1000)
			if j > 0 {
				t, speed = 71, uint64(866*j)
			}
			d.ifaces = append(d.ifaces, &iface{index: j + 1, name: name, ifType: t, speed: speed,
				mac: deviceMAC(d.macKind, d.n, j+1), physical: j == 0, up: true})
		}
		d.mgmtIf = 1
		connect(d, 1, sw, port)
		l.aps = append(l.aps, d)
	}
	l.addEndpoints()
	return l
}

// endpointIPv4 returns the documentation addresses no device uses, in order.
func endpointIPv4() []netip.Addr {
	used := map[netip.Addr]bool{hostileAddr: true, oversizedAddr: true, rogueAddr: true}
	for r, count := range map[role]int{core: Cores, distribution: Distributions, access: Accesses, accessPoint: APs} {
		for i := 1; i <= count; i++ {
			used[layoutAddress(r, i)] = true
		}
	}
	var out []netip.Addr
	for net := range subnets {
		for last := 1; last <= 223; last++ {
			if a := host(net, last); !used[a] {
				out = append(out, a)
			}
		}
	}
	return out
}

// addEndpoints spreads the synthetic end hosts over the access ports and fills
// the FDB of the access and distribution switches and the ARP (neighbour)
// table of the distribution switches.
func (l *lab) addEndpoints() {
	v4 := endpointIPv4()
	for e := 1; e <= Endpoints; e++ {
		sw := l.accesses[(e-1)%Accesses]
		port := (e-1)/Accesses%endpointPorts + 1
		mac := endpointMAC(e)
		sw.port(port).up = true
		sw.fdb = append(sw.fdb, fdbEntry{userVLAN, mac, port})
		dist := sw.links[uplinkPort]
		dist.dev.fdb = append(dist.dev.fdb, fdbEntry{userVLAN, mac, dist.port})
		v6 := netip.AddrFrom16([16]byte{0x20, 0x01, 0x0d, 0xb8, 0, 0x10, 0, byte(dist.dev.n),
			0, 0, 0, 0, 0, 0, byte(e >> 8), byte(e)})
		dist.dev.arp = append(dist.dev.arp, arpEntry{dist.dev.mgmtIf, v6, mac})
		if e <= len(v4) {
			dist.dev.arp = append(dist.dev.arp, arpEntry{dist.dev.mgmtIf, v4[e-1], mac})
		}
	}
	for _, sw := range l.accesses {
		for p, nb := range sw.links {
			// The access point's wired MAC behind its port, the gateway behind the uplink.
			mac := nb.dev.port(nb.port).mac
			if nb.dev.role == distribution {
				mac = nb.dev.chassisMAC()
			}
			sw.fdb = append(sw.fdb, fdbEntry{userVLAN, mac, p})
		}
	}
	for _, ap := range l.aps {
		sw := ap.links[1]
		dist := sw.dev.links[uplinkPort]
		dist.dev.fdb = append(dist.dev.fdb, fdbEntry{userVLAN, ap.port(1).mac, dist.port})
	}
}
