# API contract toolchain (CARD-M1-05)

`api/openapi.yaml` is the source of truth (ADR-007). This directory lints it, generates code from it and checks changes to it. It is its own Go module and npm package, so the generators never enter the server's dependency graph or the image.

Requirements: Go (see `go.mod`), Node.js 22 or later, GNU make with a POSIX shell (Git Bash on Windows).

## Commands

| Command | What it does |
|---|---|
| `make api-lint` | Redocly `recommended` (`api/redocly.yaml`) and Spectral (`api/.spectral.yaml`) with zero findings; the Spectral permission list must equal `x-onm-permission-catalogue` |
| `make api-gen` | Regenerates `internal/api/gen/**` and `web/src/api/gen/schema.d.ts` (part of `make gen`) |
| `make api-gen-check` | Regenerates, fails if the result differs from the git index, type-checks the TypeScript with `tsc --strict` (part of `make gen-check`). Stage or commit intended changes first |
| `make api-test` | `go vet` and `go test` of this module (part of `make test-unit`) |
| `make api-breaking [API_BASE=ref]` | `oasdiff breaking` against the merge base with `API_BASE` (default `origin/main`) |
| `make api-mock` | Prism mock on `http://127.0.0.1:4010` (`PORT` overrides) |
| `make api-mock-smoke` | Starts Prism, requests `GET /health`, stops it |

The mock enforces the contract's security schemes: authenticated operations need a (any) session cookie or bearer token, for example `curl -H "Authorization: Bearer test" http://127.0.0.1:4010/api/v1/sites`.

## Spike result: Go generation from OpenAPI 3.1 (SPEC-005 R1)

**`oapi-codegen` v2.9.0 generates compiling Go directly from the 3.1 document. No down-conversion to 3.0.3 is used.** `kin-openapi` v0.153.0 loads and validates the 3.1 document and applies JSON Schema 2020-12 validation in `openapi3filter`. `type: [T, 'null']` becomes `*T`; `oneOf: [X, {type: 'null'}]` becomes `*X`.

## Generated layout (contract for the handler cards)

| Package | Content |
|---|---|
| `internal/api/gen/<tag>` | One per OpenAPI tag: models, `ServerInterface` + `HandlerFromMux` (std `net/http`), `StrictServerInterface` + `NewStrictHandler`, and `Unimplemented` |
| `internal/api/gen/spec` | The embedded 3.1 document: `spec.YAML()`, `spec.Load()` |
| `internal/api/gen` | Package doc and a generated test: every operation of the document has exactly one route, and all groups mount on one `ServeMux` without conflicts |

- Each tag package is self-contained: only the models its operations use. A schema used by several tags (for example `Problem`) is a distinct Go type in each.
- Every operation must have exactly one declared tag; generation fails otherwise.
- `<tag>.HandlerFromMux(<tag>.Unimplemented{Handler: h}, mux)` serves a group that has no handlers yet. `h` writes the response; nil sends a bare `501`. The contract defines no problem code for 501.
- Request validation is not done by the generated code; it belongs to the validation middleware (CARD-M1-19).
- **The wiring must supply both strict-server error handlers** (`NewStrictHandlerWithOptions` with `RequestErrorHandlerFunc` and `ResponseErrorHandlerFunc`). The generated defaults, used by `NewStrictHandler` and by nil handlers, answer plain text instead of problem+json, and a 500 exposes the internal error string. The same applies to the `ErrorHandlerFunc` of the parameter-binding wrapper (`HandlerWithOptions`).
- A merge-patch body must be a `$ref` to a component schema without top-level `allOf`, `oneOf` or `anyOf`; generation fails otherwise.

### JSON Merge Patch bodies

A Go pointer cannot tell an absent member from `null`, which RFC 7396 needs. The generator therefore applies an overlay (to its input only, never to the contract) that types every nullable top-level property of an `application/merge-patch+json` request schema as `json.RawMessage`:

| Value of the field | Meaning |
|---|---|
| `len == 0` | absent: leave unchanged |
| `"null"` | clear |
| anything else | the new value, still JSON encoded |

## Breaking changes (SPEC-005 §3.6)

`make api-breaking` fails on any `oasdiff` finding of level `WARN` or `ERR`, unless `PR_LABELS` contains `gate:G1` **and** `info.version` is raised (minor before 1.0, major afterwards). CI passes the PR labels. `oasdiff` does not judge the `x-onm-*` extensions, so a stricter `x-onm-permission` or new step-up is not detected and must be caught in review.

## Supply chain (SEC-080)

Versions are pinned in `go.mod`/`go.sum` and `package.json`/`package-lock.json`. `npm ci` runs with `--ignore-scripts`. `package.json` raises `lodash` under `postman-collection` (a Prism dependency) to a fixed release. `npm audit` still reports 7 entries (6 high, 1 moderate) from `@faker-js/faker` (an advisory for code execution through `helpers.fake`) and `uuid`, both pinned by Prism's `postman-collection`. The tools run only on this repository's own contract, the mock is not started with `--dynamic`, and nothing here is shipped.

## Known issue in the ruleset

The `description` on line 72 of `api/.spectral.yaml` is an unquoted scalar containing `": "`. Strict YAML parsers reject it; Spectral accepts it, truncates that description and still enforces the rule. The permission check therefore parses only the rule it compares. Fixing the ruleset belongs to the Architect.
