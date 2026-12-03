# internal/httpserver

The transport layer of `onm-server` (CARD-M1-18): SPEC-004 SEC-016, SEC-017, SEC-018 (body limit), SPEC-005 D15 and §3.2.

```go
o := httpserver.OptionsFromConfig(cfg)
o.Logger, o.Problem, o.API = log, problemWriter, apiMux
o.UI, _ = fs.Sub(web.FS, "dist") // index.html at the root
s, err := httpserver.New(o)      // loads or generates the certificate
err = s.Listen()
err = s.Run(ctx)                 // returns after graceful shutdown
```

The package imports neither `internal/api/httpx` nor `web`; both are injected.

## Middleware order

Outermost first. Layers 1–4 also wrap the redirect listener (without HSTS); it has no body limit.

| # | Layer | Behaviour |
|---|---|---|
| 1 | security headers | `Content-Security-Policy: default-src 'self'; frame-ancestors 'none'`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`; `Cache-Control: no-store` on API paths; `Strict-Transport-Security` only with an operator certificate. |
| 2 | correlation id | Echoes a single `X-Correlation-ID` of 1–64 characters from `A–Z a–z 0–9 . _ -`, else generates one. Sets it on the response and in the context (`logging.CorrelationID`). |
| 3 | access log | Method, route template, status, duration. Never the path, query string, headers or body. |
| 4 | panic recovery | Redacted log, then `500 internal-error` through the problem writer. If the response had started, the connection is aborted. |
| 5 | body limit | 1 MiB, or `Options.BodyLimit(r)`. |
| 6 | dispatch | `/api`, `/api/*`, `/health`, `/ready` go to `Options.API`; everything else to the UI. |

This is the SPEC-005 §3.2 order for headers, correlation id and body limit; authentication and the later steps belong inside `Options.API`. The access log and panic recovery sit outside the body limit so that they also cover rejected and crashed requests.

## Body limit contract

- A declared `Content-Length` over the limit: `413 payload-too-large`, nothing is read, the handler does not run.
- Unknown length (chunked, HTTP/2): reading past the limit returns `*http.MaxBytesError`. **Whoever reads the body maps that error to `413 payload-too-large`** (`errors.As`). If the handler writes nothing, this package writes the 413.

## Access log route

The route is `r.Pattern` as set by `http.ServeMux`. Middleware that replaces the request (`r.WithContext`) between this package and the mux loses it; set `Options.Route` then (for example `func(r) string { _, p := mux.Handler(r); ... }`). Requests without a template log `unmatched`; UI requests log `ui`.

## TLS (SEC-016, RR-07)

- TLS 1.2 or later.
- Without `tls.cert_file`/`tls.key_file`, an ECDSA P-256 certificate valid for 825 days (NotBefore, one hour in the past, to NotAfter) is generated in `<data_dir>/tls/server.crt` and `server.key` (mode 0600), with the names of `tls.hosts`. It is reused on later starts; delete both files to generate a new one (for example after changing `tls.hosts`). An expired generated certificate is replaced at start, with a warning.
- The SHA-256 fingerprint is logged at every start, whatever `log.level` is set to, and returned by `CertificateFingerprint()` for `SystemInfo.tls_certificate_sha256`. Compare it before accepting the browser warning, or install an operator certificate.
- A certificate is read once; restart the server after replacing it.
- The HTTP listener answers `307` (with `Cache-Control: no-store`) to `https://<requested host>:<port><url>`, or `400` for an unusable `Host`, and nothing else. `<port>` is that of the HTTPS listener unless `Options.RedirectPort` is set.

## UI

Files are served from `Options.UI`. Files under `assets/` (content-hashed by Vite) are cached for a year; `index.html` and other files are `no-cache`. Any other missing path serves `index.html`; a missing asset is `404`. Dot files are never served.

## Not covered

- Responses that `net/http` produces before a handler runs (malformed request, oversized headers, plain HTTP sent to the HTTPS port) carry none of these headers.
- There is no write timeout, because of the event stream. Streams still open at shutdown are cut after the shutdown timeout, and `Run` then returns an error.
- The `/metrics` management listener is `internal/platform/metrics`.
