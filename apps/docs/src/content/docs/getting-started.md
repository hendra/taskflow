---
title: Getting Started
---

## Local (Docker)

```bash
cp .env.example .env
docker compose up --build -d
curl -s http://localhost:8080/healthz
```

## Setup admin

```bash
curl -s -X POST http://localhost:8080/api/v1/auth/setup \
  -H 'Content-Type: application/json' \
  -d '{"email":"admin@example.com","password":"change-me-now","name":"Admin","project_name":"Demo"}'
```

## Submit a job

```bash
curl -s -X POST http://localhost:8080/api/v1/projects/<PROJECT_ID>/jobs \
  -H "Authorization: Bearer $TASKFLOW_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"type":"echo","queue":"default","payload":{"hello":"world"}}'
```
