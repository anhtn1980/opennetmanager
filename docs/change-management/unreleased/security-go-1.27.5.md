### Security
- Require Go 1.27.5 and pin the container builder to its patched image. Upgrade `golang.org/x/net` to v0.64.0 for GO-2026-7051 and GO-2026-7052, with the required `x/crypto` v0.60.0 dependency.
