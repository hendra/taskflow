#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if [ "${TASKFLOW_DATABASE_URL:-}" != "" ] && [ "${TASKFLOW_INTEGRATION_TESTS:-0}" = "1" ]; then
  echo "integration: using provided TASKFLOW_DATABASE_URL"
  TASKFLOW_INTEGRATION_TESTS=1 go test ./tests/integration/... -count=1 -v
  exit 0
fi

command -v docker >/dev/null 2>&1 || { echo "integration: docker required"; exit 1; }

pick_port() {
  python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()'
}

NAME="taskflow-itest-$$-$RANDOM"
PORT="${TASKFLOW_ITEST_PORT:-$(pick_port)}"
cleanup() {
  docker rm -f "$NAME" >/dev/null 2>&1 || true
}
trap cleanup EXIT

echo "integration: starting disposable postgres container $NAME on port $PORT"
docker rm -f "$NAME" >/dev/null 2>&1 || true
docker run -d --rm --name "$NAME" -e POSTGRES_DB=taskflow -e POSTGRES_USER=taskflow -e POSTGRES_PASSWORD=taskflow -p "127.0.0.1:${PORT}:5432" postgres:16-alpine >/dev/null

echo "integration: waiting for postgres readiness"
for i in $(seq 1 60); do
  if docker exec "$NAME" pg_isready -U taskflow -d taskflow >/dev/null 2>&1; then
    break
  fi
  sleep 1
  if [ "$i" -eq 60 ]; then
    echo "integration: postgres did not become ready"
    docker logs "$NAME" | tail -50 || true
    exit 1
  fi
done

export TASKFLOW_INTEGRATION_TESTS=1
export TASKFLOW_DATABASE_URL="postgres://taskflow:taskflow@127.0.0.1:${PORT}/taskflow?sslmode=disable"
echo "integration: running tests"
go test ./tests/integration/... -count=1 -v
echo "integration: PASS"
