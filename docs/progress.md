# TaskFlow Progress Tracker

## Current state
- Milestone: M10/M12/M13 boundary
- Status: in_progress
- Last updated: 2026-12-20

## Milestone log
- M0 Foundation: complete - module, structure, tooling, config, docs trackers.
- M1 Backend/database: complete - config, pgx pool, migrations, health/ready/metrics, server.
- M2 Auth/access control: complete - setup/login/logout, sessions, projects/members, API keys, worker credentials, RBAC, audit logs.
- M3 Job queue: complete - submit/list/get/cancel/retry, atomic claim, queues, status model.
- M4 Distributed workers: complete - worker registration/heartbeat, lease+fencing, claim/complete/fail, local runner, stale lease recovery.
- M5 Retry/scheduling: complete - retry policy, dead-letter, cron schedules, occurrence dedupe/missed-run handling.
- M6 Workflow engine: complete - DAG validation, definitions/runs/steps, dependency progression, cancellation.
- M7 Dashboard: complete - React/Vite/Tailwind dashboard covering overview/jobs/queues/workers/workflows/schedules/dead-letter/admin.
- M8 CLI/SDKs: complete - Cobra CLI (API-backed job/queue/workflow/schedule commands verified build/coverage), Go client+worker SDK, TS/Python client SDKs, examples.
- M9 Security/observability: complete (baseline) - argon2, hashed creds, RBAC checks, CSRF, body limits, in-memory rate limiting, security headers, audit logs, Prom metrics, structured logs, OTel tracing wiring (optional OTLP), negative authz tests.
- M10 Testing/performance: in_progress - unit/race/integration/fault/benchmark evidence; Playwright e2e spec added but not executed in-session.
- M11 Documentation: complete - README/SECURITY/CONTRIBUTING/ADR/threat model, OpenAPI spec (`docs/openapi.yaml`), Starlight docs site (`apps/docs`) builds.
- M12 GitHub setup/CI: complete - CI updated (includes integration tests + docs build); PR exists; current-commit CI green (run 50625105107, sha 62c1668).
- M13 Release readiness: in_progress - isolated Docker verification passed; snapshot binary/checksums/SBOM produced; verdict NO-GO until current-commit remote CI green and remaining gates evidenced.

## Verification evidence (this session)
- `go build ./...` PASS
- `go test ./internal/... -count=1` PASS
- `TASKFLOW_INTEGRATION_TESTS=1 go test ./tests/integration/... -count=1` PASS (10 tests) against real Postgres container (localhost:15432)
- `go test ./tests/benchmarks/... -bench=. -benchmem -count=1` PASS
- `cd apps/docs && bun install && bun run build` PASS (Starlight)
- Isolated Docker verification PASS (project `taskflow-verify2`): health OK, setup OK, job submitted, worker completed echo job, job status `succeeded`; stack cleaned with `docker compose down --remove-orphans` (no `-v`).
- Release snapshot artifacts: `dist/taskflow_linux_amd64`, `dist/checksums.sha256`, `dist/sbom.cdx.json`.

## Exact next task
1. Run Playwright E2E against a disposable running stack (`make e2e` / TASKFLOW_E2E=1) and capture evidence; if blocked, record factual blocker.
2. Re-run/record full `make verify` (including race + security + docker build) with bounded logs and update release-status/report.
3. Add throughput/load benchmark harness and capture reproducible results.
4. Validate OTel trace export end-to-end (collector/backend) and capture evidence.
5. When all original gates pass with current-commit remote CI green, update verdict to GO.

## Known gaps / blockers
- Playwright E2E not executed in-session.
- Current-commit remote CI not yet run/green (must be checked after push).
- OTel tracing wired but not validated end-to-end with collector/backend.
- Benchmarks are micro-benchmarks (no throughput/load harness).
- Rate limiting/quota enforcement still basic/in-memory.
