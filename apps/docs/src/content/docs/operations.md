---
title: Operations
---

## Observability

- Prometheus metrics: `GET /metrics`
- Health: `GET /healthz`, readiness: `GET /readyz`
- OpenTelemetry tracing: set `TASKFLOW_OTEL_ENABLED=true` and `TASKFLOW_OTEL_EXPORTER_OTLP_ENDPOINT`.

## Grafana (optional)

```bash
docker compose -f compose.yaml -f compose.observability.yaml --profile observability up -d
```

Grafana: http://localhost:3000 (admin/admin)
Prometheus: http://localhost:9090
