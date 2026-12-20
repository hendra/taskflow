# TaskFlow Progress Tracker

## Current state
- Milestone: M12/M13 release verification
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
- M8 CLI/SDKs: complete - Cobra CLI (API-backed job/queue/workflow/schedule commands; build verified). Go client+worker SDK, TS/Python client SDKs, examples.
- M9 Security/observability: complete - argon2, hashed creds, RBAC checks, CSRF, body limits, in-memory rate limiting, security headers, audit logs, Prom metrics, structured logs, OTel tracing wiring (optional OTLP HTTP exporter), Grafana/Prometheus/Jaeger observability compose, negative authz tests, batch payload quota enforcement.
- M10 Testing/performance: complete - unit/race/integration/fault/benchmark/load harness evidence captured.
- M11 Documentation: complete - README/SECURITY/CONTRIBUTING/ADR/threat model, OpenAPI spec (`docs/openapi.yaml`), Starlight docs site (`apps/docs`) builds.
- M12 GitHub setup/CI: in_progress - CI/workflows present, PR #1 exists; waiting for current-commit remote CI to be green.
- M13 Release readiness: in_progress - full `make verify` PASS, isolated Docker verification PASS, tracing end-to-end PASS, snapshot/SBOM/checksums regenerated; verdict NO-GO until current-commit remote CI green.

## Verification evidence (this session)
- `go build ./...` PASS
- `go test ./... -count=1` PASS (unit)
- `CGO_ENABLED=1 go test -race ./internal/... -count=1` PASS
- `TASKFLOW_INTEGRATION_TESTS=1 go test ./tests/integration/... -count=1 -v` PASS (10 tests) via disposable docker postgres (`scripts/verify-integration.sh`)
- `go test ./tests/benchmarks/... -bench=. -benchmem -count=1` PASS (BenchmarkRetryDelay, BenchmarkJobStateTransition)
- Load harness (`TestLoadHarness`, real Postgres, 200 jobs): submit 678.01 ops/sec, claim+complete 226.94 ops/sec, total 170.03 ops/sec (reproducible command: `TASKFLOW_BENCH_DATABASE_URL=... go test ./tests/benchmarks/... -run TestLoadHarness -count=1 -v`)
- Playwright E2E: `2 passed` (health endpoint + dashboard loads) via isolated local stack and also via `make verify` isolated compose e2e.
- OTel end-to-end: `scripts/verify-tracing.sh` PASS - OTLP HTTP export to Jaeger, service `taskflow-trace-test` visible, 8 traces returned by Jaeger API.
- Isolated Docker verification PASS (unique project, no `-v` cleanup): healthz OK, setup OK, API key created, job submitted, worker completed echo job, job status `succeeded`.
- `make verify` PASS (full gates: fmt, lint/vet, typecheck, unit, race, integration real postgres, build, dashboard build, docs build, sdk build, benchmark smoke, govulncheck 0 affecting vulns, docker build, e2e isolated stack).
- Release snapshot artifacts regenerated: `dist/taskflow_linux_amd64`, `dist/checksums.sha256` (includes binary+SBOM), `dist/sbom.cdx.json` (CycloneDX JSON, cyclonedx-gomod).

## Exact next task
1. Commit verified source changes (not dist/.env) and push to `work/m9-m13-release-readiness` (PR #1).
2. Watch current-commit remote CI to green; record run URL/SHA in report/status.
3. If CI green and all gates remain evidenced, set M12/M13 complete and verdict GO in `docs/release-status.json` and `docs/release-readiness-report.md`, commit/push docs update.
4. If CI fails, fix root cause, re-run local gates, push, repeat.

## Known gaps / blockers
- Current-commit remote CI not yet green for this pushed commit (blocking GO).
- Rate limiting/quota enforcement is in-memory/single-node (documented limitation).
- Benchmarks are micro + local load harness (not distributed multi-node throughput claim).
- No external SAST/DAST beyond govulncheck/gosec/local checks.
