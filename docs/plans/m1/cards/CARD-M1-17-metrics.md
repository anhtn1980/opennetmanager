# CARD-M1-17: Metrics registry and /metrics endpoint

- **Spec:** M1 scope (/metrics); SPEC-001 §6.4; SPEC-004 §6
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-17-metrics`
- **Depends on:** [CARD-M1-01](CARD-M1-01-repo-skeleton.md)
- **Estimate:** S (≤ ½ day)
- **Wave:** 1
- **Labels:** `gate:G0` `milestone:M1` `wave:1` `area:platform` `size:S`

## Goal
Prometheus registry with naming rules and the handler for `/metrics`, served on a management listener.

## Owned paths (may modify only these)
- `internal/platform/metrics/`
- `docs/change-management/unreleased/CARD-M1-17.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-001 §6.4 (metric names)
- SPEC-004 §6 (security metrics list)
- docs/architecture/DESIGN_REVIEW_2026-12.md (F14)
- SPEC-004 SEC-001 (every route is authenticated except the listed ones)

## Acceptance criteria
- [ ] `metrics.Registry` wraps `prometheus/client_golang`: Go runtime, process, `onm_build_info`, HTTP server histograms (route templates only, no raw paths or IDs as labels) and constructors that enforce the `onm_` prefix and an allow-list of label names (cardinality rule, unit-tested).
- [ ] `/metrics` handler is **not** mounted on the public listener. It is served by a separate management listener (default `:9100`, never published by Compose) — interim answer to the SEC-001 gap in OQ-M1-02; if the owner chooses token authentication instead, only this package and CARD-M1-30 change.
- [ ] Helper to register the SPEC-004 §6 security counters (`onm_auth_login_failures_total`, `onm_auth_throttled_total`, `onm_audit_chain_status`, …) so the owning modules only call `Inc`.
- [ ] Tests: exposition format parses; label allow-list rejects an unknown label; handler returns only `onm_*`, `go_*`, `process_*`. `go test ./internal/platform/metrics/...`.
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-17.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-001

## Out of scope
- Domain metrics (owning cards).
- Dashboards and alerting (M3).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
