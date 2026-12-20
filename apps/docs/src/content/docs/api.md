---
title: API
---

TaskFlow exposes a REST API under `/api/v1`.

- OpenAPI spec: `docs/openapi.yaml` in the repository.
- Auth: session cookie (dashboard) or `Authorization: Bearer <api_key>` for API clients.
- Worker endpoints use worker credentials.

Core resources:
- Projects, members, API keys, worker credentials
- Jobs, queues, dead-letter
- Workflows, runs, steps
- Schedules, occurrences
- Audit logs, analytics, SSE events
