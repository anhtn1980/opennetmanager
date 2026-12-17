### Added
- `tools/devsim-gen` (CARD-M1-49): seed-deterministic generator of a tier-S simulator lab, 300 SNMP devices (2 core, 8 distribution, 130 access switches, 160 access points) of three vendors invented under enterprise OID 32473, spread over `192.0.2.0/24`, `198.51.100.0/24` and `203.0.113.0/24`. Each fixture has the system group, IF-MIB, IP-MIB, BRIDGE-MIB, Q-BRIDGE, LLDP-MIB and ENTITY-MIB tables; LLDP neighbours refer to each other, and 3,000 synthetic endpoints fill the FDB and neighbour tables. The layout is documented in `tools/devsim-gen/README.md`.
- Special fixtures: `hostile-strings` (markup, CRLF, formulas, escapes, invalid UTF-8; SEC-020), `rogue-responder`, `chassis-changed` (identity poisoning, M2) and `fdb-oversized` (110,000 FDB rows, generated only; SEC-038).
- A curated subset is committed under `testdata/fixtures/` (`tier-s/` and `special/`); a unit test fails when it differs from the generator output (`make sim-fixtures-update` rewrites it). `make sim-fixtures` writes the full sets to `bin/sim-fixtures/`.
- `tools/fixturelint`, wired into `make lint` as `fixture-lint` (SEC-085): fixtures must pass the simulator loader, and every file under `testdata/` and `tools/devsim/testdata/` may hold only documentation addresses (also in SNMP table indexes), documentation or locally administered MACs, example domains and test-only credentials.
- `make sim-tier-s`, part of `make test-integration`: generates the full set, serves it in the simulator and checks that all 300 devices answer with their own sysName over SNMPv1, v2c and v3, reporting the time and the simulator's peak memory (risk R7).

### Known limitations
- SPEC-002 golden-fixture cases (duplicates through several IPs, LLDP-only neighbour, stack) are listed as M2 inputs in the README, not implemented. Expected observations stay `[]`.
- CDP tables are not generated.
- The simulator does not change answers while it runs, so `chassis-changed` is a separate fixture that tests serve in place of `access-001`.
