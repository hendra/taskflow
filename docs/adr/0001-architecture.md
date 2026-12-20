# ADR 0001: Modular Monolith with Postgres Authority

- Status: Accepted
- Date: 2026-12-20

## Decision
Use a Go modular monolith with separate CLI subcommands for API, scheduler, and worker.
PostgreSQL is the authoritative state store. Redis is optional acceleration (notifications/rate limits) and not the source of truth.

## Rationale
- Simplifies deployment and correctness.
- Transactional job claiming and workflow transitions are natural in Postgres.
- Supports at-least-once execution with leases/fencing tokens.

## Consequences
- Horizontal scaling requires careful DB contention management.
- Redis outage degrades optional features but core queue state remains recoverable from Postgres.
