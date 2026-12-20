#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

command -v docker >/dev/null 2>&1 || { echo "tracing: docker required"; exit 1; }

pick_port() {
  python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()'
}

NAME="taskflow-trace-$$-$RANDOM"
JAEGER="taskflow-jaeger-$$-$RANDOM"
NET="taskflow-trace-net-$$-$RANDOM"
PG_PORT="${TASKFLOW_TRACE_PG_PORT:-$(pick_port)}"
JAEGER_UI_PORT="${TASKFLOW_TRACE_JAEGER_UI_PORT:-$(pick_port)}"
JAEGER_OTLP_PORT="${TASKFLOW_TRACE_JAEGER_OTLP_PORT:-$(pick_port)}"
API_PORT="${TASKFLOW_TRACE_API_PORT:-$(pick_port)}"
LOG_FILE="$(mktemp /tmp/taskflow-trace-api.XXXXXX.log)"

cleanup() {
  kill "${API_PID:-}" >/dev/null 2>&1 || true
  docker rm -f "$NAME" "$JAEGER" >/dev/null 2>&1 || true
  docker network rm "$NET" >/dev/null 2>&1 || true
  rm -f "$LOG_FILE" >/dev/null 2>&1 || true
}
trap cleanup EXIT

echo "tracing: starting jaeger"
docker rm -f "$JAEGER" >/dev/null 2>&1 || true
docker run -d --rm --name "$JAEGER" -e COLLECTOR_OTLP_ENABLED=true -p "127.0.0.1:${JAEGER_OTLP_PORT}:4318" -p "127.0.0.1:${JAEGER_UI_PORT}:16686" jaegertracing/all-in-one:1.62.0 >/dev/null

echo "tracing: starting postgres"
docker rm -f "$NAME" >/dev/null 2>&1 || true
docker run -d --rm --name "$NAME" -e POSTGRES_DB=taskflow -e POSTGRES_USER=taskflow -e POSTGRES_PASSWORD=taskflow -p "127.0.0.1:${PG_PORT}:5432" postgres:16-alpine >/dev/null

for i in $(seq 1 60); do
  if docker exec "$NAME" pg_isready -U taskflow -d taskflow >/dev/null 2>&1 \
    && docker exec "$NAME" psql -U taskflow -d taskflow -c 'select 1' >/dev/null 2>&1; then
    break
  fi
  sleep 1
  if [ "$i" -eq 60 ]; then
    echo "tracing: postgres not ready"
    docker logs "$NAME" | tail -40 || true
    exit 1
  fi
done

echo "tracing: starting taskflow api with OTLP export"
export TASKFLOW_ENV=development
export TASKFLOW_HTTP_ADDR=":${API_PORT}"
export TASKFLOW_PUBLIC_URL="http://localhost:${API_PORT}"
export TASKFLOW_DATABASE_URL="postgres://taskflow:taskflow@127.0.0.1:${PG_PORT}/taskflow?sslmode=disable"
export TASKFLOW_REDIS_ENABLED=false
export TASKFLOW_SESSION_SECRET="trace-test-secret-that-is-at-least-32-bytes-long"
export TASKFLOW_ALLOW_SETUP=true
export TASKFLOW_DASHBOARD_ENABLED=false
export TASKFLOW_LOG_LEVEL=error
export TASKFLOW_LOG_FORMAT=text
export TASKFLOW_OTEL_ENABLED=true
export TASKFLOW_OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:${JAEGER_OTLP_PORT}/v1/traces"
export TASKFLOW_OTEL_SERVICE_NAME="taskflow-trace-test"

go run ./cmd/taskflow serve > "$LOG_FILE" 2>&1 & API_PID=$!

for i in $(seq 1 90); do
  if curl -fsS "http://127.0.0.1:${API_PORT}/healthz" >/dev/null 2>&1; then break; fi
  if ! kill -0 "$API_PID" >/dev/null 2>&1; then
    echo "tracing: api exited early"
    tail -120 "$LOG_FILE" || true
    exit 1
  fi
  sleep 1
  if [ "$i" -eq 90 ]; then
    echo "tracing: api not ready"
    tail -120 "$LOG_FILE" || true
    exit 1
  fi
done

echo "tracing: generating requests"
curl -fsS "http://127.0.0.1:${API_PORT}/healthz" >/dev/null
curl -fsS "http://127.0.0.1:${API_PORT}/readyz" >/dev/null
curl -fsS "http://127.0.0.1:${API_PORT}/metrics" >/dev/null || true
sleep 3

echo "tracing: querying jaeger for service traces"
FOUND=0
for i in $(seq 1 20); do
  RESP=$(curl -fsS "http://127.0.0.1:${JAEGER_UI_PORT}/api/services" 2>/dev/null || true)
  echo "services=$RESP"
  if echo "$RESP" | grep -q "taskflow-trace-test"; then
    FOUND=1
    break
  fi
  sleep 2
done

if [ "$FOUND" != "1" ]; then
  echo "tracing: expected service not found in Jaeger"
  echo "jaeger logs:"; docker logs "$JAEGER" | tail -60 || true
  echo "api logs:"; tail -60 "$LOG_FILE" || true
  exit 1
fi

TRACES=$(curl -fsS "http://127.0.0.1:${JAEGER_UI_PORT}/api/traces?service=taskflow-trace-test&limit=5" 2>/dev/null || true)
COUNT=$(echo "$TRACES" | grep -o '"traceID"' | wc -l | tr -d ' ')
echo "trace_count=$COUNT"
if [ "${COUNT:-0}" -lt 1 ]; then
  echo "tracing: no traces returned"
  exit 1
fi

echo "tracing: PASS (service visible in Jaeger, traces=$COUNT)"
