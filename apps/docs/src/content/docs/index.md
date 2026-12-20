---
title: TaskFlow
description: Distributed job queue and workflow orchestration engine.
---

TaskFlow is a Go-based distributed job queue and workflow orchestration engine.

- PostgreSQL is the authoritative state store.
- Redis is used for coordination/rate-limit support (optional degradation path).
- Workers use lease + fencing tokens for safe at-least-once execution.

See [Getting Started](./getting-started/) and [API](./api/).
