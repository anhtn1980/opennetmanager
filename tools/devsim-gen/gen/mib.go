package gen

import (
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// record is one line of a .snmprec file.
type record struct {
	arcs       []uint64
	tag, value string
}

type records []record

func parseArcs(oid string) []uint64 {
	var out []uint64
	for _, s := range strings.Split(oid, ".") {
		n, err := strconv.ParseUint(s, 10, 32)
		if err != nil {
			panic("bad OID " + oid)
		}
		out = append(out, n)
	}
	return out
}

func oid(prefix string, index ...uint64) []uint64 {
	return append(parseArcs(prefix), index...)
}

func (r *records) add(arcs []uint64, tag, value string) {
	*r = append(*r, record{arcs, tag, value})
}

func (r *records) integer(arcs []uint64, v int) { r.add(arcs, "2", strconv.Itoa(v)) }
func (r *records) counter32(arcs []uint64, v uint32) {
	r.add(arcs, "65", strconv.FormatUint(uint64(v), 10))
}
func (r *records) gauge(arcs []uint64, v uint64) {
	r.add(arcs, "66", strconv.FormatUint(min(v, 1<<32-1), 10))
}
func (r *records) ticks(arcs []uint64, v uint32) {
	r.add(arcs, "67", strconv.FormatUint(uint64(v), 10))
}
func (r *records) counter64(arcs []uint64, v uint64) { r.add(arcs, "70", strconv.FormatUint(v, 10)) }
func (r *records) objectID(arcs []uint64, v string)  { r.add(arcs, "6", v) }
func (r *records) octets(arcs []uint64, b []byte)    { r.add(arcs, "4x", hex.EncodeToString(b)) }
func (r *records) ipAddress(arcs []uint64, v [4]byte) {
	r.add(arcs, "64", fmt.Sprintf("%d.%d.%d.%d", v[0], v[1], v[2], v[3]))
}

// str writes printable ASCII as text and anything else in hexadecimal, so the
// file stays one record per line.
func (r *records) str(arcs []uint64, s string) {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			r.octets(arcs, []byte(s))
			return
		}
	}
	r.add(arcs, "4", s)
}

func macArcs(mac []byte) []uint64 {
	out := make([]uint64, len(mac))
	for i, b := range mac {
		out[i] = uint64(b)
	}
	return out
}

// render sorts the records by OID, as snmpsim requires, and writes them.
func (r records) render() []byte {
	slices.SortFunc(r, func(a, b record) int { return slices.Compare(a.arcs, b.arcs) })
	var b strings.Builder
	for i, rec := range r {
		if i > 0 && slices.Equal(r[i-1].arcs, rec.arcs) {
			panic(fmt.Sprintf("duplicate OID %v", rec.arcs))
		}
		parts := make([]string, len(rec.arcs))
		for j, a := range rec.arcs {
			parts[j] = strconv.FormatUint(a, 10)
		}
		fmt.Fprintf(&b, "%s|%s|%s\n", strings.Join(parts, "."), rec.tag, rec.value)
	}
	return []byte(b.String())
}

const (
	mib2      = "1.3.6.1.2.1"
	sysPrefix = mib2 + ".1"
	ifEntry   = mib2 + ".2.2.1"
	ifXEntry  = mib2 + ".31.1.1.1"
	ipAddr    = mib2 + ".4.20.1"
	ipNetPhys = mib2 + ".4.35.1"
	dot1dBase = mib2 + ".17.1"
	fdbEntryO = mib2 + ".17.7.1.2.2.1"
	vlanName  = mib2 + ".17.7.1.4.3.1.1"
	entPhys   = mib2 + ".47.1.1.1.1"
	lldpLoc   = "1.0.8802.1.1.2.1.3"
	lldpRem   = "1.0.8802.1.1.2.1.4.1.1"
	lldpMan   = "1.0.8802.1.1.2.1.4.2.1"
	example   = "1.3.6.1.4.1.32473"
)

// LLDP system capability bits (IEEE 802.1AB), first octet.
func capabilities(r role) []byte {
	switch r {
	case core, distribution:
		return []byte{0x28, 0} // bridge, router
	case access:
		return []byte{0x20, 0} // bridge
	default:
		return []byte{0x30, 0} // bridge, WLAN access point
	}
}

func (d *device) sysDescr() string {
	return fmt.Sprintf("%s %s %s, software %s (synthetic)", d.model.vendor, d.model.name, d.role, d.model.firmware)
}

func (d *device) sysObjectID() string { return example + "." + d.model.oid }

// records renders every MIB table of the device.
func (d *device) records() records {
	var r records
	rng := d.rng
	services := 2
	if d.role == core || d.role == distribution {
		services = 6
	}
	r.str(oid(sysPrefix+".1.0"), d.sysDescr())
	r.objectID(oid(sysPrefix+".2.0"), d.sysObjectID())
	r.ticks(oid(sysPrefix+".3.0"), uint32(rng.IntN(1<<30)))
	r.str(oid(sysPrefix+".4.0"), "noc@example.net")
	r.str(oid(sysPrefix+".5.0"), d.sysName)
	r.str(oid(sysPrefix+".6.0"), fmt.Sprintf("Lab building A, rack %d", (d.n-1)/20+1))
	r.integer(oid(sysPrefix+".7.0"), services)

	r.integer(oid(mib2+".2.1.0"), len(d.ifaces))
	for _, f := range d.ifaces {
		i := uint64(f.index)
		oper, in, out := 2, uint64(0), uint64(0)
		if f.up {
			oper = 1
			in, out = rng.Uint64N(1<<40), rng.Uint64N(1<<40)
		}
		mac := f.mac
		if f.ifType == 24 {
			mac = nil
		}
		r.integer(oid(ifEntry+".1", i), f.index)
		r.str(oid(ifEntry+".2", i), f.name)
		r.integer(oid(ifEntry+".3", i), f.ifType)
		r.integer(oid(ifEntry+".4", i), 1500)
		r.gauge(oid(ifEntry+".5", i), f.speed*1_000_000)
		r.octets(oid(ifEntry+".6", i), mac)
		r.integer(oid(ifEntry+".7", i), 1)
		r.integer(oid(ifEntry+".8", i), oper)
		r.counter32(oid(ifEntry+".10", i), uint32(in))
		r.counter32(oid(ifEntry+".16", i), uint32(out))
		r.str(oid(ifXEntry+".1", i), f.name)
		r.counter64(oid(ifXEntry+".6", i), in)
		r.counter64(oid(ifXEntry+".10", i), out)
		r.gauge(oid(ifXEntry+".15", i), f.speed)
		r.str(oid(ifXEntry+".18", i), f.alias)
	}

	a := d.addr.As4()
	addrIdx := macArcs(a[:])
	mask := [4]byte{255, 255, 255, 0}
	if d.ifaces[d.mgmtIf-1].ifType == 24 {
		mask = [4]byte{255, 255, 255, 255}
	}
	r.ipAddress(oid(ipAddr+".1", addrIdx...), a)
	r.integer(oid(ipAddr+".2", addrIdx...), d.mgmtIf)
	r.ipAddress(oid(ipAddr+".3", addrIdx...), mask)

	for _, e := range d.arp {
		b := e.addr.AsSlice()
		family := uint64(1)
		if e.addr.Is6() {
			family = 2
		}
		idx := append([]uint64{uint64(e.ifIndex), family, uint64(len(b))}, macArcs(b)...)
		r.octets(oid(ipNetPhys+".4", idx...), e.mac)
		r.integer(oid(ipNetPhys+".7", idx...), 3) // dynamic
		r.integer(oid(ipNetPhys+".8", idx...), 1) // reachable
	}

	if len(d.vlans) > 0 {
		ports := 0
		for _, f := range d.ifaces {
			if f.physical {
				ports++
				r.integer(oid(dot1dBase+".4.1.2", uint64(f.index)), f.index)
			}
		}
		r.octets(oid(dot1dBase+".1.0"), d.chassisMAC())
		r.integer(oid(dot1dBase+".2.0"), ports)
		for vlan, name := range d.vlans {
			r.str(oid(vlanName, uint64(vlan)), name)
		}
	}
	for _, e := range d.fdb {
		idx := append([]uint64{uint64(e.vlan)}, macArcs(e.mac)...)
		r.integer(oid(fdbEntryO+".2", idx...), e.port)
		r.integer(oid(fdbEntryO+".3", idx...), 3) // learned
	}

	r.integer(oid(lldpLoc+".1.0"), 4) // chassis id is a MAC address
	r.octets(oid(lldpLoc+".2.0"), d.chassisMAC())
	r.str(oid(lldpLoc+".3.0"), d.sysName)
	r.str(oid(lldpLoc+".4.0"), d.sysDescr())
	for port, nb := range d.links {
		p := uint64(port)
		local := d.port(port)
		r.integer(oid(lldpLoc+".7.1.2", p), 5) // interface name
		r.str(oid(lldpLoc+".7.1.3", p), local.name)
		r.str(oid(lldpLoc+".7.1.4", p), local.name)
		far := nb.dev.port(nb.port)
		idx := []uint64{0, p, 1}
		r.integer(oid(lldpRem+".4", idx...), 4)
		r.octets(oid(lldpRem+".5", idx...), nb.dev.chassisMAC())
		r.integer(oid(lldpRem+".6", idx...), 5)
		r.str(oid(lldpRem+".7", idx...), far.name)
		r.str(oid(lldpRem+".8", idx...), far.name)
		r.str(oid(lldpRem+".9", idx...), nb.dev.sysName)
		r.str(oid(lldpRem+".10", idx...), nb.dev.sysDescr())
		r.octets(oid(lldpRem+".11", idx...), capabilities(nb.dev.role))
		r.octets(oid(lldpRem+".12", idx...), capabilities(nb.dev.role))
		na := nb.dev.addr.As4()
		man := append(append(idx, 1, 4), macArcs(na[:])...)
		r.integer(oid(lldpMan+".3", man...), 2) // ifIndex
		r.integer(oid(lldpMan+".4", man...), nb.dev.mgmtIf)
	}

	r.str(oid(entPhys+".2", 1), d.model.vendor+" "+d.model.name+" chassis")
	r.integer(oid(entPhys+".4", 1), 0)
	r.integer(oid(entPhys+".5", 1), 3) // chassis
	r.str(oid(entPhys+".7", 1), "Chassis")
	r.str(oid(entPhys+".8", 1), "A")
	r.str(oid(entPhys+".10", 1), d.model.firmware)
	r.str(oid(entPhys+".11", 1), d.serial)
	r.str(oid(entPhys+".12", 1), d.model.vendor)
	r.str(oid(entPhys+".13", 1), d.model.name)
	r.integer(oid(entPhys+".16", 1), 1) // field-replaceable
	return r
}
