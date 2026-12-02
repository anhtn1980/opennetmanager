# ADR-003: Database — PostgreSQL for relational data and metrics

- **Status:** Accepted
- **Date:** 2026-12-02
- **Decision owner:** Project owner

## Context
We need relational inventory with history, a job queue, and time-series metrics at tier S/M scale (ADR-001).

## Options considered
1. **PostgreSQL only** (metrics in native partitioned tables, TimescaleDB optional).
2. PostgreSQL plus a dedicated TSDB (VictoriaMetrics/Prometheus). Better for metrics, but a second stateful service to run.
3. SQLite for single-node use. Simple, but limited concurrency and no path to multi-site.
4. Supporting both SQLite and PostgreSQL. Doubles the test matrix.

## Decision
Option 1. PostgreSQL 16+ is the only supported database. Metric samples go into time-partitioned tables (daily partitions for raw data, hourly rollups) behind a `MetricStore` interface, so that a TSDB can be swapped in later if tier M requires it. Migrations are versioned SQL files applied by the server at start-up with a migration lock. Use the `inet`/`cidr`/`macaddr` types for addressing.

## Consequences
Backup is a single tool (`pg_dump` plus the vault key). Retention is implemented by dropping partitions. Metric query performance must be load-tested at tier M.

## Follow-up actions
Data model v2 spec (M0.5-03); migration tooling (M1-03).
