# Coding Standards

- Prefer clear, typed interfaces and small cohesive modules.
- Keep domain logic independent of vendor SDKs and transport details.
- Validate external input at boundaries.
- Use structured logs with correlation IDs; redact secrets.
- Make jobs bounded, cancellable and retry-safe.
- Add tests for domain rules, API contracts and plugin behavior.
- Document public interfaces and compatibility changes.
- Follow the selected language/framework conventions after the M1 stack ADR.
