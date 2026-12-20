# TaskFlow Progress Tracker

## Current state
- Milestone: M11/M12 boundary
- Status: in_progress
- Last updated: 2026-12-20

## Milestone log
- M0 Foundation: complete - module, structure, tooling, config, docs trackers.
- M1 Backend/database: complete - config, pgx pool, migrations, health/ready/metrics, server.
- M2 Auth/access control: complete (baseline) - setup/login/logout, sessions, projects/members, API keys, worker credentials, RBAC, audit logs.
- M3 Job queue: complete (baseline) - submit/list/get/cancel/retry, atomic claim, queues, status model.
- M4 Distributed workers: complete (baseline) - worker registration/heartbeat, lease+fencing, claim/complete/fail, local runner, stale lease recovery.
- M5 Retry/scheduling: complete (baseline) - retry policy, dead-letter, cron schedules, occurrence dedupe/missed-run handling.
- M6 Workflow engine: complete (baseline) - DAG validation, definitions/runs/steps, dependency progression, cancellation.
- M7 Dashboard: complete (baseline) - React/Vite/Tailwind dashboard covering overview/jobs/queues/workers/workflows/schedules/dead-letter/admin.
- M8 CLI/SDKs: complete (baseline) - Cobra CLI, Go client+worker SDK, TS/Python client SDKs, examples.
- M9 Security/observability: in_progress (baseline done) - argon2, hashed creds, RBAC checks, security headers, audit logs, Prom metrics, structured logs; threat model doc added; rate-limit hardening/OTel wiring needs more work.
- M10 Testing/performance: in_progress - unit tests pass (jobs/retry/dag/security/config); integration/fault/e2e/benchmarks not fully executed in this session.
- M11 Documentation: in_progress - README, SECURITY, CONTRIBUTING, ADR, threat model added; Astro Starlight site scaffold pending.
- M12 GitHub setup/CI: pending - repo/workflows/security settings/remote CI not configured from this session.
- M13 Release readiness: pending.

## Verification evidence (this session)
- `go vet ./...` passed.
- `go test ./internal/jobs ./internal/retry ./internal/workflows ./internal/security ./internal/config -count=1` passed.
- Local smoke test (Docker Postgres/Redis): setup -> worker credential -> submit job -> local worker executed -> job succeeded.

## Known gaps / blockers
- Full integration/fault-injection/e2e/benchmark suites not executed.
- GitHub repo creation/security settings/CI runs not performed.
- OTel tracing and rate limiting need hardening.
- Dashboard build not validated in this session (npm deps not installed here).
- Final release-readiness report and GO verdict not issued.

## Update (continuation session)
- Added API body-limit, in-memory rate limiting, CSRF enforcement for session mutating requests.
- Dashboard API client now sends CSRF header.
- Added real Postgres integration tests (`tests/integration/engine_test.go`) covering atomic concurrent claims, lease fencing stale completion rejection, retry->dead-letter, idempotency+project isolation, queue pause/resume, workflow dependency resolution.
- Upgraded `chi` and `pgx` to address govulncheck findings.
- Built dashboard (`bun install && bun run build`) successfully.
- Pushed branch and opened PR: https://github.com/hendra/taskflow/pull/1
- CI (latest) passed: https://github.com/hendra/taskflow/actions/runs/50619553783
- CodeQL (latest) passed: https://github.com/hendra/taskflow/actions/runs/50619553836
- GitHub settings: delete-branch-on-merge enabled, discussions enabled, vulnerability alerts/private reporting enabled; default-branch ruleset updated with required status checks (go, dashboard, analyze (go), analyze (javascript-typescript)); release-tag ruleset already present.
- Verdict remains NO-GO (M9-M13 incomplete).
