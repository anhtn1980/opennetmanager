# devsim-gen: tier-S synthetic fixtures

Test tool (CARD-M1-49; SPEC-003 §3.16, PRD §3 tier S). It writes a seed-deterministic lab of 300 SNMP devices for the simulator in `tools/devsim`, plus special fixtures for the threat-model tests. `tools/fixturelint` keeps every fixture synthetic (SEC-085). Neither tool is shipped.

## Use
Run from the repository root.

| Command | What it does |
|---|---|
| `make sim-fixtures` | write the full tier-S set and the special fixtures to `bin/sim-fixtures/` (git ignores `bin/`), verify and lint them |
| `make sim-fixtures-update` | rewrite the curated subset committed under `testdata/fixtures/` |
| `make sim-tier-s` | generate the full set, run it in the simulator (Docker), check that all 300 devices answer with their own sysName, report time and peak memory; part of `make test-integration` |
| `make fixture-lint` | lint `testdata/` and `tools/devsim/testdata/`; part of `make lint` |
| `make sim-up SIM_FIXTURES=bin/sim-fixtures/tier-s` | serve the full set for manual work |

`go run ./tools/devsim-gen generate --set tier-s|special|curated --out DIR [--seed N] [--fdb-rows N]` and `verify --fixtures DIR [--devices N] [--neighbours]` are the underlying commands. The default seed is 1. The same seed always gives the same bytes; a unit test compares `testdata/fixtures/` with the generator, so change the generator and the committed files together.

## Layout
| Role | Count | Model (vendor, sysObjectID below `1.3.6.1.4.1.32473`) | Addresses | Interfaces |
|---|---|---|---|---|
| core | 2 | Example Networks EX-C9000 (`.10.1`) | `192.0.2.1`–`.2` | 12 × 10G, `Loopback0` |
| distribution | 8 | Example Networks EX-D5000 (`.10.2`) | `192.0.2.11`–`.18` | 20 × 10G, `Vlan10` |
| access | 130 | odd: Example Networks EX-A2400 (`.10.3`); even: Sample Systems SS-2400P (`.20.1`) | `192.0.2.21`–`.110`, `198.51.100.1`–`.40` | 26 × 1G, `Vlan1` or `irb-1` |
| access point | 160 | Demo Wireless DW-600 (`.30.1`) | `198.51.100.101`–`.160`, `203.0.113.1`–`.100` | `eth0`, `wlan0`, `wlan1` |

Links, each visible in LLDP from both ends (chassis id, port name, sysName, capabilities, management address):

- `core-1` port 1 ↔ `core-2` port 1;
- `dist-N` ports 1 and 2 ↔ `core-1` and `core-2` port N+2;
- `access-NNN` port 25 ↔ `dist-⌈NNN/17⌉` port 3–19;
- `ap-NNN` `eth0` ↔ `access-((NNN−1) mod 130 + 1)` port 24 (port 23 for `ap-131` to `ap-160`).

Endpoints: 3,000 synthetic hosts spread over access ports 1–22. Each is in the FDB (Q-BRIDGE `dot1qTpFdbTable`, VLAN 10) of its access switch and of the distribution switch above it, and in that distribution switch's neighbour table (IP-MIB `ipNetToPhysicalTable`) with an address in `2001:db8:10:<n>::/64`. The 366 documentation IPv4 addresses no device uses are also given to the first endpoints, so the neighbour table holds both families. Access switches also learn their access point's MAC and the gateway's.

Tables per device: system group, IF-MIB `ifTable` and `ifXTable`, IP-MIB `ipAddrTable` (management address), `ipNetToPhysicalTable` (distribution), BRIDGE-MIB `dot1dBasePortIfIndex`, Q-BRIDGE `dot1qTpFdbTable` and `dot1qVlanStaticName` (distribution and access), LLDP-MIB local and remote tables with management addresses, ENTITY-MIB chassis (`entPhysicalSerialNum` is unique). CDP is not simulated.

All fixtures share the test-only community `test-community` and the SNMPv3 authPriv user `test-user-tiers`; the simulator serves each fixture as its own engine.

MAC addresses are locally administered: `02:4f:4e:<kind|n>:<n>:<port>`, kind `0x1_` device, `0x2_` endpoint, `0x3_` the changed chassis, `0x4_` the oversized FDB.

## Committed subset
`testdata/fixtures/tier-s/`: `core-1`, `dist-1`, `access-001` (Example Networks), `access-002` (Sample Systems), `ap-001`, linked to each other. Their LLDP neighbours outside the subset are not fixtures there.

`testdata/fixtures/special/` (SPEC-004 §8):

| Fixture | Address | Purpose |
|---|---|---|
| `hostile-strings` | `203.0.113.201` | sysName, sysDescr, sysContact, sysLocation, ifName and ifAlias carry markup, CRLF and header injection, spreadsheet formulas, terminal escapes, a bidirectional override, invalid UTF-8, a NUL byte, template and lookup syntax and a 255-octet value (SEC-020) |
| `rogue-responder` | `192.0.2.200` | unknown device inside the tier-S range that answers the tier-S credentials, has an unknown sysObjectID and claims a one-sided LLDP neighbour (`core-1`); M2 tests read the simulator log to see which credentials discovery sent it |
| `chassis-changed` | `192.0.2.21` | `access-001` with the same address, sysName and serial number but another chassis id and MAC addresses (identity poisoning); tests serve it instead of `access-001` |
| `fdb-oversized` | `203.0.113.202` | generated only (about 6 MB): an access switch with 110,000 FDB entries (`--fdb-rows`), above the 100,000-row bound of SEC-038 and the 50,000-entry stream of C-COL-03, for bounded-walk tests |

The simulator does not change answers while it runs (`faults` are not simulated yet), so changes of identity are separate fixtures.

## Fixture lint
`tools/fixturelint DIR...` fails when:

- a directory with `fixture.yaml` or `fixture.json` is refused by the simulator loader (schema, `sanitization.synthetic: true`, management address, test-only credentials, enterprise OIDs), or a set of fixtures repeats an id or address;
- any file holds an IPv4 or IPv6 address outside `192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24` and `2001:db8::/32` (masks and `0.0.0.0` are allowed), including addresses in the indexes of `atTable`, `ipAddrTable`, `ipRouteTable`, `ipNetToMediaTable`, `ipAddressTable`, `ipNetToPhysicalTable` and the LLDP management address tables;
- a MAC address, in colon, dash or Cisco notation, in a 6-octet binary value or in an FDB index, is outside `00:00:5e:00:53:xx` and the locally administered range;
- a host name ends in a common real top-level domain and is not under `example.com`, `example.net`, `example.org`, `.example`, `.test`, `.invalid` or `.localhost`;
- a password, passphrase, community, secret, token or key value does not contain `test` and looks real (a factory default such as `public`, or 6 or more characters), or the file holds a private key, an AWS, GitHub or Slack token or a JSON web token;
- a file is binary or a link.

Values that may be secrets are never printed.

## M2 inputs (not implemented here)
Golden fixtures for SPEC-002 identity reconciliation, to be built on this generator in M2:

- duplicate devices reached through several IPs (one device answering on its management address and on a second documentation address with the same chassis id and serial);
- an LLDP-only neighbour (a device seen only in another device's LLDP remote table, with no SNMP fixture);
- a stacked switch (one sysName, several `entPhysicalTable` chassis entries with their own serial numbers);
- the VRRP virtual IP, MAC change, RMA replacement, relocation and VM cases of the SPEC-002 list;
- expected observations (`expected/*.json`) for each capability; the generated files hold `[]`.
