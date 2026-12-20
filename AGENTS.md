# TaskFlow Agent / Contributor Guide

## Project
TaskFlow is a Go-based distributed job queue and workflow orchestration engine.
PostgreSQL is the authoritative state store. Redis is used for notifications/rate limiting and optional coordination.

## Key invariants
- At-least-once execution; handlers must be idempotent.
- Never claim exactly-once for external side effects.
- Job/workflow state transitions are transactional and validated.
- Workers authenticate with scoped credentials; lease + fencing token required for completion/progress.
- No arbitrary code execution from API payloads. Only registered handlers.
- Do not log secrets or raw sensitive payloads by default.

## Dev commands
- `make setup` - install deps
- `make dev` - run API
- `make test` - unit tests
- `make test-race` - race tests
- `make integration` - integration tests (real Postgres/Redis)
- `make e2e` - Playwright e2e
- `make verify` - release gates

## Layout
- `cmd/taskflow` - CLI entrypoint
- `internal/` - application packages
- `pkg/` - public Go SDK/client packages
- `sdk/` - TS/Python SDKs
- `apps/dashboard` - React dashboard
- `apps/docs` - Astro Starlight docs
- `migrations/` - SQL migrations
- `tests/` - integration/e2e/chaos/benchmarks

## Safety
- Run tests after changes. Do not disable security controls to pass tests.
- Use real Postgres/Redis for integration tests (no SQLite substitutes for queue semantics).
