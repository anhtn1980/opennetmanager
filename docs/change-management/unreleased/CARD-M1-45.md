### Added
- CARD-M1-45: `onm-server` container image (`deploy/docker/Dockerfile`): web UI and Go server built in stages, linux/amd64 and linux/arm64, `distroless/static` pinned by digest, user `65532:65532`, no shell, writable `/var/lib/onm` (SEC-073, SEC-081).
- CARD-M1-45: `make image`, `image-multiarch`, `image-verify`, `image-sbom`, `image-scan` and the `ci-image` workflow (check name `image`): smoke test, SPDX SBOMs as CI artifacts (SEC-083), Grype and binary govulncheck gated by `tools/ci/vulngate`. Nothing is pushed to a registry.
