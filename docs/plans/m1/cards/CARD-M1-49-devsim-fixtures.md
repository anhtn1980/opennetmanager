# CARD-M1-49: Tier-S synthetic fixture generator and fixture lint

- **Spec:** M1 scope (SNMP simulator fixtures for tier S in CI); SPEC-003 §3.16
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-49-devsim-fixtures`
- **Depends on:** [CARD-M1-11](CARD-M1-11-devsim-runtime.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 2
- **Labels:** `gate:G0` `milestone:M1` `wave:2` `area:test` `size:M`

## Goal
A deterministic generator for a tier-S lab (300 devices, 3,000 endpoints worth of FDB/ARP data) plus a lint that keeps fixtures synthetic.

## Owned paths (may modify only these)
- `tools/devsim-gen/`
- `testdata/fixtures/`
- `tools/fixturelint/`
- `make/sim-fixtures.mk`
- `docs/change-management/unreleased/CARD-M1-49.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-003 §3.16 (format, sanitisation), `schemas/simulator-fixture.schema.json`
- PRD §3 (tier S), §6 (/22 with 300 SNMP devices)
- SPEC-004 §8 (hostile strings, oversized tables, rogue responder)
- SPEC-001 §8 (fixtures needed)

## Acceptance criteria
- [ ] `tools/devsim-gen` writes a seed-deterministic set of 300 fixtures (vendors invented under enterprise OID 32473; sysName, IF-MIB, IP-MIB, Q-BRIDGE, LLDP, ENTITY tables) spread over `192.0.2.0/24`, `198.51.100.0/24` and `203.0.113.0/24`, with a documented layout (core, distribution, access, AP) so LLDP neighbours reference each other; committed output is limited to a small curated subset in `testdata/fixtures/`, the full set is generated in CI.
- [ ] Special fixtures: hostile strings, an oversized FDB table (bounded-walk tests), a rogue responder, a device answering with a changed chassis id (identity poisoning, M2).
- [ ] `tools/fixturelint` fails the build when a fixture or any file under `testdata/` contains an address outside the documentation ranges, a MAC outside `00:00:5e:00:53:xx` / locally administered, a non-example domain, a real-looking community/password, or lacks `sanitization.synthetic: true` (SEC-085); wired into `LINT_TARGETS`.
- [ ] `make sim-tier-s` starts the simulator (CARD-M1-11) with the full set; the smoke check confirms 300 distinct sysNames answer; runs in `ci-integration.yml` through `INTEGRATION_TARGETS` (time budget and memory recorded in the PR, risk R7).
- [ ] Golden-fixture hooks for SPEC-002 (duplicate devices via several IPs, LLDP-only neighbour, stack) are listed as M2 inputs in the README; they are not implemented here.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-49.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-085

## Out of scope
- SSH/HTTP fixtures, expected-observation golden files (M2/M4).
- Identity golden fixtures under `docs/specs/fixtures/` (spec-owned).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
