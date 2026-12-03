### Security
- Upgraded indirect Go dependencies with known advisories: `github.com/klauspost/compress` 1.20.1 to 1.20.2 (GO-2026-6865 / GHSA-fpmh-frq8-7rj8), `go.opentelemetry.io/otel`, `otel/metric` and `otel/trace` 1.44.0 to 1.47.0 (GO-2026-6974, GO-2026-6975) and `golang.org/x/crypto` 0.58.0 to 0.59.0 (GO-2026-5932). This adds the indirect module `go.opentelemetry.io/otel/log` 1.47.0 (Apache-2.0).
- `tools/apigen` (development tooling, not shipped): `uuid` under `postman-collection` is overridden from 8.3.2 to 11.1.1 (GHSA-w5hq-g745-h8pq).
