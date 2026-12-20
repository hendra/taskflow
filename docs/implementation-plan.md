# TaskFlow Implementation Plan

## Mission
Build TaskFlow v0.1.0-rc.1: a self-hosted distributed job queue and workflow orchestration engine (Go + Postgres + Redis + React dashboard).

## Architecture (modular monolith)
- Single Go module/binary with subcommands: `taskflow serve|scheduler start|worker start|migrate ...`
- PostgreSQL: authoritative state (jobs, attempts, leases, workflows, schedules, users, audit).
- Redis: notifications/pubsub, rate-limit counters, ephemeral coordination cache. Durable state recoverable from Postgres.
- API: net/http + chi, versioned `/api/v1`.
- Worker runtime: in-process poller claiming jobs via `FOR UPDATE SKIP LOCKED` with lease/fencing tokens.
- Scheduler: durable cron/one-time scheduler with unique occurrence IDs + transactional dedupe.
- Workflows: versioned DAG definitions + durable runs/steps; dependency transitions in DB transactions.
- Dashboard: React + TS + Vite + Tailwind + shadcn/ui, served by API in prod or separately in dev.
- SDKs: Go (client+worker), TypeScript (client), Python (client).

## Delivery semantics
- At-least-once execution. Job handlers must be idempotent.
- Lease + fencing token prevents stale worker writes.
- Postgres outage: API/worker/scheduler fail readiness; no silent state loss.
- Redis outage: notifications/rate-limit degrade; core queueing/claiming/scheduling continue (polling fallback).

## Milestones
- M0 Foundation: module, structure, tooling, config skeleton, docs trackers.
- M1 Backend/db: config, pgx pool, migrations, redis client, health/ready/metrics, server.
- M2 Auth/RBAC: users/sessions/projects/members/api keys/worker creds, RBAC, audit.
- M3 Jobs: schema, state machine, submit/list/get/cancel/retry, atomic claim, queues.
- M4 Workers: register/heartbeat/claim/complete/fail, leases, fencing, recovery, worker runtime.
- M5 Retry/scheduling: retry policies, dead-letter, cron scheduler, dedupe, missed-run policy.
- M6 Workflows: DAG validation, definitions/versions/runs/steps, fan-out/fan-in, recovery.
- M7 Dashboard: real UI for overview/jobs/queues/workers/workflows/schedules/DLQ/admin.
- M8 CLI/SDKs: cobra commands, Go/TS/Python SDKs, examples.
- M9 Security/observability: hardening, threat model, metrics/traces/logging, audit.
- M10 Tests/perf: unit/integration/fault/e2e/race/benchmarks.
- M11 Docs: README, Starlight docs, API docs, architecture/security docs.
- M12 GitHub/CI: repo, protections, security features, workflows, green CI.
- M13 Release readiness: verify, review, docker fresh install, release artifacts, report.

## Key design decisions
- SQL-first with pgx + hand-written typed queries (small, explicit, no sqlc generation dependency).
- Chi router, stdlib-compatible middleware.
- SSE for live updates (simple, no websocket infra).
- Argon2id passwords, SHA-256 hashed API keys (shown once).
- No arbitrary code exec; handlers are registered by name.
- Cron via robfig/cron/v3 parser + our durable occurrence records.

## Verification gates
Per milestone: fmt/vet/lint/tests relevant. Final: `make verify` + docker compose up + e2e + race + benchmarks.
