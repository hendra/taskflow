# TaskFlow

[![CI](https://github.com/hendra/taskflow/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/hendra/taskflow/actions/workflows/ci.yml)
[![CodeQL](https://github.com/hendra/taskflow/actions/workflows/codeql.yml/badge.svg?branch=main)](https://github.com/hendra/taskflow/actions/workflows/codeql.yml)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![Release](https://img.shields.io/github/v/release/hendra/taskflow?include_prereleases&label=release)](https://github.com/hendra/taskflow/releases)

**TaskFlow** is an open-source distributed job queue and workflow orchestration engine with durable execution, intelligent retries, cron scheduling, worker coordination, and real-time observability.

> Status: **v0.1.0-rc.1** (experimental prerelease). TaskFlow is usable for evaluation and early adoption. It provides at-least-once execution (not exactly-once for external side effects). See [`docs/release-status.json`](docs/release-status.json), [`docs/release-readiness-report.md`](docs/release-readiness-report.md), and [`docs/progress.md`](docs/progress.md) for verified status.

## Features

- Durable job queue backed by PostgreSQL (authoritative state)
- Atomic job claiming with `FOR UPDATE SKIP LOCKED`
- Worker leases, heartbeats, fencing tokens, and stale-lease recovery
- Retries with exponential backoff + jitter and dead-letter queue
- Cron scheduling with timezone support and durable occurrence dedupe
- Workflow DAG engine (versioned definitions, runs, step dependencies, fan-out/fan-in)
- REST API + SSE event stream
- React/TypeScript dashboard
- Go SDK (client + worker runtime), TypeScript client SDK, Python client SDK
- Prometheus metrics, structured JSON logs, OpenTelemetry tracing (OTLP/HTTP)
- Docker Compose local deployment

## Screenshots

| Dashboard Overview | Jobs | Workflow DAG |
|---|---|---|
| ![Overview](docs/screenshots/overview.png) | ![Jobs](docs/screenshots/jobs.png) | ![Workflow](docs/screenshots/workflow.png) |

Screenshots are captured from the Playwright e2e verification flow against a real local TaskFlow stack.

## Architecture

```mermaid
flowchart LR
  C[Client / SDK / Dashboard] --> API[TaskFlow API]
  API --> PG[(PostgreSQL\nsource of truth)]
  API --> R[(Redis\nnotifications/rate limits)]
  S[Scheduler] --> PG
  W[Worker] --> API
  W -->|claim/heartbeat/complete/fail| API
  API --> Q[Job/Workflow Engine]
  Q --> PG
  API --> OBS[Prometheus / OTel]
```

### Delivery semantics

- **At-least-once execution**. Handlers must be idempotent.
- PostgreSQL stores jobs, attempts, leases, workflows, schedules, and audit logs.
- Redis is used for notifications/rate limiting and optional coordination; durable queue state remains in PostgreSQL.
- Worker completion requires a valid lease/fencing token; stale workers cannot complete a reclaimed job.

## Install (Docker, recommended)

Prerequisites: Docker + Docker Compose.

```bash
git clone https://github.com/hendra/taskflow.git
cd taskflow
cp .env.example .env
docker compose up --build -d
```

Services:
- API + dashboard: http://localhost:8080
- Health: http://localhost:8080/healthz
- Ready: http://localhost:8080/readyz
- Metrics: http://localhost:8080/metrics

## Install (from source)

Prerequisites: Go 1.27+, PostgreSQL, Redis (optional), Bun (for dashboard build).

```bash
git clone https://github.com/hendra/taskflow.git
cd taskflow
cp .env.example .env
make build
./bin/taskflow migrate up
./bin/taskflow serve
# in another terminal
./bin/taskflow scheduler start
./bin/taskflow worker start --project-id <PROJECT_ID> --queues default
```

## Quick start

### First-run setup

```bash
curl -s -X POST http://localhost:8080/api/v1/auth/setup \
  -H 'Content-Type: application/json' \
  -d '{"email":"admin@example.com","name":"Admin","password":"password123","project_name":"Demo"}'
```

### Submit a job

```bash
curl -s -X POST http://localhost:8080/api/v1/projects/<PROJECT_ID>/jobs \
  -H 'Content-Type: application/json' \
  -H 'X-CSRF-Token: <csrf-cookie-value>' \
  -b cookies.txt \
  -d '{"type":"echo","queue":"default","payload":{"hello":"world"}}'
```

## CLI

```bash
taskflow serve
taskflow scheduler start
taskflow worker start --project-id <PROJECT_ID> --queues default
taskflow migrate up
taskflow migrate status
taskflow doctor
taskflow config validate
taskflow version
```

## SDKs

- **Go**: `pkg/client` (client) and `pkg/worker` (worker runtime) - see [`examples/go`](examples/go)
- **TypeScript**: [`sdk/typescript`](sdk/typescript) - see [`examples/typescript`](examples/typescript)
- **Python**: [`sdk/python`](sdk/python) - see [`examples/python`](examples/python)

Go client example:

```go
c := client.New("http://localhost:8080", apiKey)
job, err := c.SubmitJob(ctx, projectID, taskflow.CreateJobRequest{
    Type: "email.send",
    Queue: "default",
    Payload: map[string]any{"to": "user@example.com"},
})
```

## Development

```bash
make setup
make lint
make typecheck
make test
make build
make verify
```

## Benchmarks (actual, reproducible)

Micro-benchmarks (`go test ./tests/benchmarks/... -bench=. -benchmem -count=1`):

| Benchmark | Result | Allocations |
|---|---:|---:|
| BenchmarkRetryDelay-8 | 20833261 iters, 57.98 ns/op | 0 B/op, 0 allocs/op |
| BenchmarkJobStateTransition-8 | 144679303 iters, 8.30 ns/op | 0 B/op, 0 allocs/op |

Environment: Intel(R) Core(TM) i7-9700K CPU @ 3.60GHz (8 cores), 14 GiB RAM, Linux 7.0.0-48-generic x86_64, Go 1.27.5. Single-node local measurement; not a distributed throughput claim.

## Security

See [SECURITY.md](SECURITY.md) and [docs/security/threat-model.md](docs/security/threat-model.md).

## Limitations (v0.1.0-rc.1)

- At-least-once delivery only (no exactly-once for external side effects).
- Workflow progression is driven by scheduler/engine loop and API hooks (durable, simple).
- API rate limiting/quota enforcement is in-memory (single-node).
- Benchmarks are micro + local harness (not a distributed throughput claim).
- No external SAST/DAST beyond govulncheck/gosec/CodeQL/Gitleaks/Trivy checks performed for this release.

## License

Apache 2.0. See [LICENSE](LICENSE).
