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
- Fixed PR-head CodeQL code-scanning failure (3 alerts): logout/CSRF-clear cookie now sets Secure (matches session policy), DB pool config uses bounded int32 parsing (`getenvInt32`).
- `go test ./internal/config/... ./internal/api/... -count=1` PASS after fix.
- `make verify` PASS (fmt, lint/vet, typecheck, unit, race, integration real postgres, build, dashboard build, docs build, sdk build, benchmark smoke, govulncheck 0 affecting vulns, docker build, tracing OTLP/Jaeger, e2e isolated stack) on code commit `e2ecfc0c1a40293397945648bb10ba451536fa09`.
- Playwright E2E: `2 passed` (health endpoint + dashboard loads) via isolated docker stack (inside verify).
- OTel end-to-end: tracing gate PASS inside verify (OTLP HTTP export to Jaeger).
- Release snapshot artifacts present: `dist/taskflow_linux_amd64`, `dist/checksums.sha256`, `dist/sbom.cdx.json`.
- Remote CI (latest code commit e2ecfc0c1a40293397945648bb10ba451536fa09): CI success https://github.com/hendra/taskflow/actions/runs/50633225957 ; CI success https://github.com/hendra/taskflow/actions/runs/50633219042 ; CodeQL success https://github.com/hendra/taskflow/actions/runs/50633225969 ; PR CodeQL check-run PASS.
- Remote CI (prior code commit a4d87bdd5d915c0c073d612e274eafaabddcbaf7): CI success https://github.com/hendra/taskflow/actions/runs/50631723330 ; CI success https://github.com/hendra/taskflow/actions/runs/50631718647 ; CodeQL success https://github.com/hendra/taskflow/actions/runs/50631723697
- Remote CI (docs commit 1e32e53206df82b97de300545595dd0db5bdc97d): CI success https://github.com/hendra/taskflow/actions/runs/50632352220 ; CI success https://github.com/hendra/taskflow/actions/runs/50632348046 ; CodeQL success https://github.com/hendra/taskflow/actions/runs/50632352180
- Remote CI (latest docs commit 8d96fe6a4fe8cfd8399570cf40fcfff4c85b8453): CI success https://github.com/hendra/taskflow/actions/runs/50633573446 ; CI success https://github.com/hendra/taskflow/actions/runs/50633568943 ; CodeQL success https://github.com/hendra/taskflow/actions/runs/50633573647

## Exact next task
1. No blocking release task. PR #1 is ready for review/merge decision by maintainer (do not merge automatically).

## Known gaps / blockers
- Rate limiting/quota enforcement is in-memory/single-node (documented limitation).
- Benchmarks are micro + single-node load harness (not distributed multi-node throughput claim).
- No external SAST/DAST beyond govulncheck/gosec/local checks.
- SDKs exist but no automated cross-language contract CI.
- CLI has command coverage but no dedicated CLI unit tests (low risk; build/package tests pass).
