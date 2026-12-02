# ADR-006: Web UI — React + TypeScript + Vite

- **Status:** Accepted
- **Date:** 2026-12-02
- **Decision owner:** Project owner

## Decision
A single-page app built with React, TypeScript and Vite, using a typed API client generated from OpenAPI (ADR-007). Topology rendering uses Cytoscape.js and charts use a standard charting library. i18n supports English and Vietnamese from the first screen. The built assets are embedded into the Go binary so that one artifact is shipped. A PWA (installable on mobile) is planned after M3.

## Consequences
The UI never calls plugins or devices directly; it only talks to the API. UI work can proceed in parallel against a mock server generated from the OpenAPI contract.
