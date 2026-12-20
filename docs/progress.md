# TaskFlow Progress Tracker

## Current state
- Milestone: M13 release readiness (complete)
- Status: complete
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
- M8 CLI/SDKs: complete - Cobra CLI (API-backed job/queue/workflow/schedule + serve/migrate/scheduler/worker/doctor/config/init/version commands; build verified). Go client+worker SDK, TS/Python client SDKs, examples.
- M9 Security/observability: complete - argon2, hashed creds, RBAC checks, CSRF, body limits, in-memory rate limiting, security headers, audit logs, Prom metrics, structured logs, OTel tracing wiring (optional OTLP HTTP exporter), Grafana/Prometheus/Jaeger observability compose, negative authz tests, batch payload quota enforcement.
- M10 Testing/performance: complete - unit/race/integration/fault/benchmark/load harness evidence captured.
- M11 Documentation: complete - README/SECURITY/CONTRIBUTING/ADR/threat model, OpenAPI spec (`docs/openapi.yaml`), Starlight docs site (`apps/docs`) builds.
- M12 GitHub setup/CI: complete - CI/workflows present, PR #1 exists, current code commit CI green.
- M13 Release readiness: complete - full `make verify` PASS (includes tracing+e2e), tracing end-to-end PASS, isolated Docker verification PASS (prior recorded), artifacts present, remote CI/CodeQL green.

## Verification evidence (this session)
- Fixed make-verify blocker: e2e/integration/tracing scripts now pick ephemeral free ports; added tracing gate to `make verify`; removed unused Dockerfile syntax pin that caused transient registry fetch failure.
- Fixed tracing verify flake (this run): `scripts/verify-tracing.sh` now waits for real SQL readiness (`pg_isready` + `select 1`), detects early API exit, and uses a unique temp log file. Re-verified tracing PASS (service `taskflow-trace-test`, 8 traces).
- `go build ./...` PASS
- `go test ./... -count=1` PASS (unit)
- `CGO_ENABLED=1 go test -race ./internal/... -count=1` PASS
- `TASKFLOW_INTEGRATION_TESTS=1 go test ./tests/integration/... -count=1 -v` PASS (10 tests) via disposable docker postgres (`scripts/verify-integration.sh`)
- `go test ./tests/benchmarks/... -bench=. -benchmem -count=1` PASS (BenchmarkRetryDelay, BenchmarkJobStateTransition)
- Load harness (prior verified, reproducible): `TestLoadHarness` real Postgres, 200 jobs: submit 678.01 ops/sec, claim+complete 226.94 ops/sec, total 170.03 ops/sec.
- Playwright E2E: `2 passed` (health endpoint + dashboard loads) via isolated docker stack (`scripts/verify-e2e.sh` / `make verify`).
- OTel end-to-end: `scripts/verify-tracing.sh` PASS - OTLP HTTP export to Jaeger, service `taskflow-trace-test` visible, 8 traces returned by Jaeger API.
- `make verify` PASS (fmt, lint/vet, typecheck, unit, race, integration real postgres, build, dashboard build, docs build, sdk build, benchmark smoke, govulncheck 0 affecting vulns, docker build, tracing OTLP/Jaeger, e2e isolated stack).
- Release snapshot artifacts present: `dist/taskflow_linux_amd64`, `dist/checksums.sha256`, `dist/sbom.cdx.json`.
- Remote CI (code commit 406a3d2fb9bc32f78cbedf644276a1c53be71aa8): CI success https://github.com/hendra/taskflow/actions/runs/50629545663 ; CI success https://github.com/hendra/taskflow/actions/runs/50629540726 ; CodeQL success https://github.com/hendra/taskflow/actions/runs/50629545599
- Remote CI (latest code commit a4d87bdd5d915c0c073d612e274eafaabddcbaf7): CI success https://github.com/hendra/taskflow/actions/runs/50631723330 ; CI success https://github.com/hendra/taskflow/actions/runs/50631718647 ; CodeQL success https://github.com/hendra/taskflow/actions/runs/50631723697
- Remote CI (docs commit 1a106c838c58c286ec0190654f0760e9d3fae2a5): CI success https://github.com/hendra/taskflow/actions/runs/50629921976 ; CI success https://github.com/hendra/taskflow/actions/runs/50629917284 ; CodeQL success https://github.com/hendra/taskflow/actions/runs/50629922046
- Remote CI (docs commit 5b5a85db7f5a79ea0c79dbce2f82e0f6e11ea4e8): CI success https://github.com/hendra/taskflow/actions/runs/50630146999 ; CI success https://github.com/hendra/taskflow/actions/runs/50630142881 ; CodeQL success https://github.com/hendra/taskflow/actions/runs/50630147127
- Remote CI (docs commit 6eaefa7fdcde32a0e04acff7e9cfd457cb0f1496): CI success https://github.com/hendra/taskflow/actions/runs/50630396980 ; CI success https://github.com/hendra/taskflow/actions/runs/50630392714 ; CodeQL success https://github.com/hendra/taskflow/actions/runs/50630396841
- Remote CI (latest docs commit 23821a6b9df22a9c9e73bfadc8d82a1945c6ea3c): CI success https://github.com/hendra/taskflow/actions/runs/50632125274 ; CI success https://github.com/hendra/taskflow/actions/runs/50632120092 ; CodeQL success https://github.com/hendra/taskflow/actions/runs/50632125314

## Exact next task
1. No blocking release task. PR #1 is ready for review/merge decision by maintainer (do not merge automatically).

## Known gaps / blockers
- Rate limiting/quota enforcement is in-memory/single-node (documented limitation).
- Benchmarks are micro + single-node load harness (not distributed multi-node throughput claim).
- No external SAST/DAST beyond govulncheck/gosec/local checks.
- SDKs exist but no automated cross-language contract CI.
- CLI has command coverage but no dedicated CLI unit tests (low risk; build/package tests pass).
