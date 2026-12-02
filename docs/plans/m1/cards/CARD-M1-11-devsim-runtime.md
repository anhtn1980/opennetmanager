# CARD-M1-11: Device simulator runtime (SNMP) and CI smoke

- **Spec:** SPEC-003 §9 P-08 (SNMP part pulled into M1); SPEC-003 §3.16
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-11-devsim-runtime`
- **Depends on:** [CARD-M1-01](CARD-M1-01-repo-skeleton.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 1
- **Labels:** `gate:G0` `milestone:M1` `wave:1` `area:test` `size:M`

## Goal
A test-only SNMP simulator that serves fixtures on documentation-range addresses in an isolated Docker network, so M2 discovery can be tested in CI. SNMP only; SSH and HTTP simulation stay in M4.

## Owned paths (may modify only these)
- `tools/devsim/`
- `make/sim.mk`
- `docs/change-management/unreleased/CARD-M1-11.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-003 §3.16 (fixture format, sanitisation rules)
- schemas/simulator-fixture.schema.json
- SPEC-004 §8 (hostile strings, oversized tables, rogue responder)

## Acceptance criteria
- [ ] Runtime decision recorded in the PR (OQ-M1-13): containerised `snmpsim` (BSD-2) behind a small Go or shell launcher, or a Go simulator. It must serve SNMP v1/v2c/v3 from `.snmprec` fixtures, one fixture per address, on `192.0.2.0/24`, `198.51.100.0/24`, `203.0.113.0/24` inside a Docker network created by `make sim-up`.
- [ ] A fixture loader validates `fixture.yaml` against `schemas/simulator-fixture.schema.json`, refuses non-documentation management addresses and non-synthetic fixtures (SPEC-003 §3.16 sanitisation rules).
- [ ] Three baseline synthetic fixtures under `tools/devsim/testdata/` (L2 switch, router, AP) answer sysDescr/sysName/sysObjectID and IF-MIB walks; one fixture contains hostile strings (`<script>`, CRLF, `=cmd`) for SEC-020 tests.
- [ ] `make sim-smoke` (added to `INTEGRATION_TARGETS`) boots the simulator and checks `snmpget`/`snmpwalk` against all baseline fixtures with v2c and v3 authPriv; runs in `ci-integration.yml` without editing the workflow.
- [ ] Documentation: `tools/devsim/README.md` (how to add a fixture, how M2 tests attach to the network).
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-11.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-085

## Out of scope
- Tier-S fixture generator and fixture lint (CARD-M1-49).
- SSH/HTTP simulation, conformance kit (M4).
- Any real device data.
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
