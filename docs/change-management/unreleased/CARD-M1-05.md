### Added
- OpenAPI toolchain (CARD-M1-05): Redocly and Spectral lint with zero findings and a permission-catalogue check, Go code generated per OpenAPI tag under `internal/api/gen/` (strict server, `Unimplemented` 501 stubs, embedded 3.1 document), TypeScript types in `web/src/api/gen/`, drift and breaking-change checks, a Prism mock, the `ci-api` workflow and Dependabot configuration. See `tools/apigen/README.md`.
- Go dependencies of the generated code: `github.com/getkin/kin-openapi`, `github.com/oapi-codegen/runtime` (both on the M1 allow-list).
