# ADR-004: Job scheduling and queue on PostgreSQL

- **Status:** Accepted
- **Date:** 2026-12-02
- **Decision owner:** Project owner

## Context
Discovery, polling, backup and notification jobs need durable, retryable and bounded execution.

## Options considered
Redis-based queue, NATS JetStream, RabbitMQ, or **a Postgres-backed queue (`SELECT … FOR UPDATE SKIP LOCKED`, e.g. the River library)**.

## Decision
Use a Postgres-backed durable job queue for discovery, backup and notifications. Use an in-memory scheduler with Postgres-persisted schedules for high-frequency polling (availability and counters), so that the queue is not flooded every 60 s. Per-target and per-plugin concurrency limits, timeouts and cancellation are mandatory.

## Consequences
No extra infrastructure in v1. When remote collectors arrive (ADR-012), jobs are dispatched over the collector gRPC stream rather than a new broker. NATS is reconsidered only if tier-M load tests fail.
