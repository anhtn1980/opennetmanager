### Added
- SNMP device simulator for tests (`tools/devsim`, CARD-M1-11): `snmpsim` in a container serves synthetic fixtures over SNMP v1, v2c and v3, one engine per documentation address, inside isolated Docker networks. `make sim-up`, `make sim-down`, `make sim-validate`; `make sim-smoke` is part of the integration tests (SEC-085).
- Fixture loader that validates `fixture.yaml` against `schemas/simulator-fixture.schema.json` and refuses non-documentation addresses, non-synthetic data, real vendor OIDs and credentials that are not test values.
- Three synthetic baseline fixtures (L2 switch, router, access point with hostile strings for SEC-020 tests).
