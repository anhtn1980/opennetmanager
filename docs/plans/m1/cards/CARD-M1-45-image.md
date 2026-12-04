# CARD-M1-45: Container image: multi-stage build, multi-arch, SBOM, pinned base

- **Spec:** SPEC-004 SEC-073, SEC-081, SEC-083; ADR-009
- **Gate:** G0
- **Assignee (agent/human):** unassigned
- **Branch:** `agent/CARD-M1-45-image`
- **Depends on:** [CARD-M1-07](CARD-M1-07-ci-security.md), [CARD-M1-08](CARD-M1-08-web-scaffold.md)
- **Estimate:** M (≤ 2 days)
- **Wave:** 2
- **Labels:** `gate:G0` `milestone:M1` `wave:2` `area:deploy` `size:M`

## Goal
Build the single `onm-server` image (Go binary with embedded UI) for amd64 and arm64 in CI.

## Owned paths (may modify only these)
- `deploy/docker/`
- `.dockerignore`
- `.github/workflows/ci-image.yml`
- `make/image.mk`
- `docs/change-management/unreleased/CARD-M1-45.md`

## Read-only references
- `AGENTS.md`, `docs/development/AGENT_WORKFLOW.md`, [M1_PLAN.md](../M1_PLAN.md) §2 (conventions) and §5 (ownership map)
- SPEC-004 SEC-073, SEC-081, SEC-083, SEC-082
- ADR-009
- CARD-M1-08 (web build, `web/embed.go`)

## Acceptance criteria
- [ ] Multi-stage Dockerfile: Node build of `web/`, Go build with `-trimpath` and version ldflags, final stage `gcr.io/distroless/static` (or equivalent minimal) **pinned by digest**, non-root numeric UID, no shell, `ENTRYPOINT ["/onm-server"]` (SEC-073, SEC-081).
- [ ] `ci-image.yml` builds `linux/amd64` and `linux/arm64` with Buildx on every pull request (push to a registry is **not** part of M1: no release or tag, G2), runs the container `--version` smoke on amd64, and generates an SBOM (Syft, SPDX JSON) uploaded as a CI artifact (SEC-083).
- [ ] Image scan (Trivy or Grype) of the built image fails on high/critical findings unless excepted in `tools/ci/vuln-exceptions.yaml` (owned by CARD-M1-07; this card only reads it).
- [ ] `make image` builds locally; image size and build time recorded in the PR (arm64 via QEMU may be slow, see risk R5).
- [ ] No secrets in build args or layers (checked with `docker history` in the PR).
- [ ] `make check` passes locally and in CI; every new test was executed and its output is linked in the PR (never report a test as passing unless it ran).
- [ ] A changelog fragment `docs/change-management/unreleased/CARD-M1-45.md` is added (Reporter folds fragments into CHANGELOG; cards do not edit CHANGELOG, status or handover files).
- [ ] Only the owned paths below were modified; `go.mod`/`go.sum`/`web/package*.json` changed only through `go mod tidy` / `npm install` (M1_PLAN §2.1).

## SEC items implemented or affected
- SEC-073
- SEC-081
- SEC-083

## Out of scope
- Compose service definition (CARD-M1-46).
- Signing, provenance, release publishing (M5/G2).
- Any change to specs, ADRs, `api/openapi.yaml`, `proto/`, CHANGELOG, status or handover files. If the spec is wrong or silent, stop, record the problem on the issue and return it to the Architect (AGENT_WORKFLOW §4.6).
- Device configuration writes (disabled until M6).

## Notes from reviews and ADRs (added by the Planner, 2026-12-04)
- [#73](https://github.com/anhtn1980/opennetmanager/pull/73): `web-build` is not in `BUILD_TARGETS`; the image build must run it before building the server, or the binary embeds a stale UI.

## Evidence (filled in by implementer)
- PR:
- Test output:
- Notes / limitations:
