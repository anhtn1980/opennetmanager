# CARD-M1-06: Proto toolchain: buf lint, breaking check, Go codegen

- **Spec:** SPEC-003 §9 P-01 (pulled into M1 by the roadmap and ADR-016)
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-06-proto-buf`
- **Depends on:** [CARD-M1-01](CARD-M1-01-repo-skeleton.md)
- **Estimate:** S (≤ ½ day)
- **Wave:** 1
- **Labels:** `gate:G0` `milestone:M1` `wave:1` `area:proto` `size:S`

## Goal
Put the approved plugin proto under CI (lint and breaking-change detection) and generate the Go bindings that the M2 built-in SNMP reader will emit.

## Owned paths (may modify only these)
- `buf.yaml`
- `buf.gen.yaml`
- `gen/`
- `.github/workflows/ci-proto.yml`
- `make/proto.mk`
- `docs/change-management/unreleased/CARD-M1-06.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- proto/onm/plugin/v1/*.proto
- SPEC-003 §3.12 (versioning), §9 P-01, §10 Q1
- ADR-015

## Acceptance criteria
- [ ] `buf lint` passes on `proto/` with the `STANDARD` ruleset (exceptions, if any, are listed in `buf.yaml` with a reason).
- [ ] `buf breaking --against` the base branch runs in CI; a breaking change fails unless the PR is labelled `gate:G1`.
- [ ] `buf generate` writes Go code to `gen/go/` (path matches `go_package` in the protos; module path from CARD-M1-01); `make gen-check` fails on drift. Python generation is **not** part of M1 (SDK work, M4).
- [ ] The generated package compiles (`go build ./gen/...`) and the Go module needs only `google.golang.org/protobuf` and `google.golang.org/grpc` (BSD-3 / Apache-2.0).
- [ ] `ci-proto.yml` runs on every pull request (no path filter).
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-06.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-080

## Out of scope
- Plugin host, SDKs, conformance kit (M4).
- Editing any `.proto` file (contract change, G1).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
