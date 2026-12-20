#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if [ "${TASKFLOW_E2E:-0}" = "1" ] && [ "${TASKFLOW_E2E_BASE_URL:-}" != "" ]; then
  echo "e2e: using provided TASKFLOW_E2E_BASE_URL=$TASKFLOW_E2E_BASE_URL"
  cd apps/dashboard
  bun run test:e2e
  exit 0
fi

command -v docker >/dev/null 2>&1 || { echo "e2e: docker required"; exit 1; }
command -v bun >/dev/null 2>&1 || { echo "e2e: bun required"; exit 1; }

pick_port() {
  python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()'
}

PROJECT="taskflow-e2e-$$-$RANDOM"
PORT="${TASKFLOW_E2E_PORT:-$(pick_port)}"
OVERRIDE="$(mktemp /tmp/taskflow-e2e-compose.XXXXXX.yaml)"
cleanup() {
  docker compose -p "$PROJECT" -f compose.yaml -f "$OVERRIDE" down --remove-orphans >/dev/null 2>&1 || true
  rm -f "$OVERRIDE" || true
}
trap cleanup EXIT

cat > "$OVERRIDE" <<YAML
services:
  postgres:
    ports: !override []
  redis:
    ports: !override []
  api:
    ports: !override
      - "127.0.0.1:${PORT}:8080"
  scheduler:
    ports: !override []
YAML

echo "e2e: building and starting isolated stack project=$PROJECT port=$PORT"
docker compose -p "$PROJECT" -f compose.yaml -f "$OVERRIDE" up -d --build

echo "e2e: waiting for healthz"
for i in $(seq 1 90); do
  if curl -fsS "http://127.0.0.1:${PORT}/healthz" >/dev/null 2>&1; then
    break
  fi
  sleep 2
  if [ "$i" -eq 90 ]; then
    echo "e2e: healthz did not become ready"
    docker compose -p "$PROJECT" -f compose.yaml -f "$OVERRIDE" logs --tail=120 api || true
    exit 1
  fi
done

echo "e2e: starting background worker bootstrap (waits for project creation)"
(
  for i in $(seq 1 120); do
    PID=$(docker compose -p "$PROJECT" -f compose.yaml -f "$OVERRIDE" exec -T postgres psql -U taskflow -d taskflow -tAc "select id from projects order by created_at asc limit 1" 2>/dev/null | tr -d '[:space:]' || true)
    if [ -n "$PID" ]; then
      echo "e2e: detected project $PID, starting worker"
      docker compose -p "$PROJECT" -f compose.yaml -f "$OVERRIDE" run -d --name "${PROJECT}-worker" --no-deps -e TASKFLOW_DATABASE_URL=postgres://taskflow:taskflow@postgres:5432/taskflow?sslmode=disable -e TASKFLOW_REDIS_URL=redis://redis:6379/0 worker worker start --project-id "$PID" --queues default --concurrency 2 >/dev/null 2>&1 || true
      exit 0
    fi
    sleep 2
  done
  echo "e2e: worker bootstrap timed out (no project found)"
) &
WORKER_BOOTSTRAP_PID=$!

echo "e2e: running Playwright functional tests"
cd apps/dashboard
if [ ! -d node_modules ]; then
  bun install --frozen-lockfile 2>/dev/null || bun install
fi
# Ensure chromium is available; bounded best-effort install.
bunx playwright install chromium >/dev/null 2>&1 || true
TASKFLOW_E2E_BASE_URL="http://127.0.0.1:${PORT}" TASKFLOW_E2E=1 bunx playwright test --reporter=list
echo "e2e: PASS"
