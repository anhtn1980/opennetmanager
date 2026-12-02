# Test Strategy

## Required layers
- Unit tests for domain logic and normalization.
- Contract tests for API and plugin interfaces.
- Integration tests for persistence and job execution.
- Adapter tests using mocks/simulators and documented device fixtures.
- End-to-end tests for critical operator workflows.

## Quality gates
Formatting, linting, type checks, automated tests and dependency/security checks should run in CI. Never claim a test passed unless it was executed and its result recorded.

## Safety
Use synthetic or sanitized network fixtures. Do not test against networks without explicit authorization.
