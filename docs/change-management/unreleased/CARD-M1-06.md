### Added
- Proto toolchain for the plugin protocol `onm.plugin.v1` (CARD-M1-06, SPEC-003 P-01): `buf` lint (`STANDARD`, no exceptions), a breaking-change check against the PR base that fails unless the PR is labelled `gate:G1`, and a `proto` CI workflow.
- Generated Go bindings in `gen/go/onm/plugin/v1`, with a drift check in `make gen-check`.
- Runtime dependencies `google.golang.org/protobuf` (BSD-3-Clause) and `google.golang.org/grpc` (Apache-2.0).
