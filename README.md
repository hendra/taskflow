# TaskFlow

**TaskFlow** is an open-source distributed job queue and workflow orchestration engine with durable execution, intelligent retries, cron scheduling, worker coordination, and real-time observability.

> Status: v0.1.0-rc.1 (release candidate in progress). This repository contains a working core engine, API, dashboard, SDKs, and deployment assets. See `docs/release-status.json` and `docs/progress.md` for verified status.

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
- Prometheus metrics, structured JSON logs
- Docker Compose local deployment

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
```

### Delivery semantics

- **At-least-once execution**. Handlers must be idempotent.
- PostgreSQL stores jobs, attempts, leases, workflows, schedules, and audit logs.
- Redis is optional acceleration; durable state remains recoverable from PostgreSQL.

## Quick start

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

## Go SDK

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
```

## Security

See [SECURITY.md](SECURITY.md) and [docs/security/threat-model.md](docs/security/threat-model.md).

## Limitations (v0.1.0-rc.1)

- At-least-once delivery only (no exactly-once for external side effects).
- Workflow progression is driven by scheduler/engine loop and API hooks (simple but durable).
- API rate limiting and advanced quota enforcement are minimal and need hardening.
- Astro Starlight docs site is scaffolded; primary docs are in `docs/` and README.
- Benchmarks and full fault-injection suite should be run in CI/controlled environment before production use.

## License

Apache 2.0. See [LICENSE](LICENSE).
