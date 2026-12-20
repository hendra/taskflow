SHELL := /bin/bash
.DEFAULT_GOAL := help

APP := taskflow
PKG := ./...
BIN_DIR := ./bin
COVER := coverage.out

export CGO_ENABLED ?= 0

.PHONY: help setup dev lint fmt typecheck test test-race integration e2e security benchmark build docker-build docs-build sdk-build verify clean

help: ## Show targets
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS=":.*?## "}; {printf "%-18s %s\n", $$1, $$2}'

setup: ## Install local dev dependencies
	go mod download
	@if [ -f apps/dashboard/package.json ]; then cd apps/dashboard && bun install; fi
	@if [ -f apps/docs/package.json ]; then cd apps/docs && bun install; fi
	@if [ -f sdk/typescript/package.json ]; then cd sdk/typescript && bun install; fi
	@if [ -f sdk/python/pyproject.toml ]; then cd sdk/python && (command -v uv >/dev/null 2>&1 && uv sync --dev || python3 -m pip install -e '.[dev]'); fi

dev: ## Run API locally (requires Postgres/Redis)
	go run ./cmd/taskflow serve

fmt: ## Format Go code
	gofmt -w $$(find . -name '*.go' -not -path './apps/*' -not -path './sdk/*')

fmt-check: ## Check Go formatting
	@test -z "$$(gofmt -l $$(find . -name '*.go' -not -path './apps/*' -not -path './sdk/*'))" || (echo "gofmt needed:"; gofmt -l $$(find . -name '*.go' -not -path './apps/*' -not -path './sdk/*'); exit 1)

dashboard-build: ## Build dashboard
	@if [ -f apps/dashboard/package.json ]; then cd apps/dashboard && (test -d node_modules || bun install) && bun run typecheck && bun run build; else echo "dashboard not configured" && exit 1; fi

lint: ## Run Go lint checks
	@test -z "$$(gofmt -l $$(find . -name '*.go' -not -path './apps/*' -not -path './sdk/*'))" || (echo "gofmt needed:"; gofmt -l $$(find . -name '*.go' -not -path './apps/*' -not -path './sdk/*'); exit 1)
	go vet ./...
	@if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run ./...; else echo "golangci-lint not installed; go vet/gofmt checks passed"; fi

typecheck: ## Typecheck Go and frontend/sdk TS
	go vet ./...
	@if [ -f apps/dashboard/package.json ]; then cd apps/dashboard && bun run typecheck; fi
	@if [ -f sdk/typescript/package.json ]; then cd sdk/typescript && bun run typecheck; fi

test: ## Run Go unit tests
	go test ./... -count=1

test-race: ## Run Go tests with race detector
	CGO_ENABLED=1 go test -race ./... -count=1

integration: ## Run integration tests (requires Postgres/Redis env or testcontainers)
	TASKFLOW_INTEGRATION_TESTS=1 go test ./tests/integration/... -count=1 -v

e2e: ## Run Playwright e2e tests (requires running stack)
	@if [ -f apps/dashboard/package.json ]; then cd apps/dashboard && (test -d node_modules || bun install) && bunx playwright install --with-deps chromium >/dev/null 2>&1 || bunx playwright install chromium >/dev/null 2>&1 || true && bun run test:e2e; else echo "dashboard e2e not configured" && exit 1; fi

security: ## Run security checks
	go vet ./...
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...
	@if command -v gosec >/dev/null 2>&1; then gosec ./...; else echo "gosec not installed; govulncheck+vet ran"; fi

benchmark: ## Run benchmarks
	go test ./tests/benchmarks/... -bench=. -benchmem -count=1

build: ## Build server binary
	mkdir -p $(BIN_DIR)
	go build -o $(BIN_DIR)/$(APP) ./cmd/taskflow

docker-build: ## Build docker image
	docker build -t taskflow:dev .

docs-build: ## Build docs site
	@if [ -f apps/docs/package.json ]; then cd apps/docs && (test -d node_modules || bun install) && bun run build; else echo "docs not configured" && exit 1; fi

sdk-build: ## Build SDK packages
	@if [ -f sdk/typescript/package.json ]; then cd sdk/typescript && bun run build; fi
	@if [ -f sdk/python/pyproject.toml ]; then cd sdk/python && python3 -m build; fi

verify: ## Run release verification gates
	@set -euo pipefail; \
	echo "== verify: fmt =="; $(MAKE) fmt-check; \
	echo "== verify: lint/vet =="; $(MAKE) lint; \
	echo "== verify: typecheck =="; $(MAKE) typecheck; \
	echo "== verify: unit tests =="; $(MAKE) test; \
	echo "== verify: race =="; $(MAKE) test-race; \
	echo "== verify: build =="; $(MAKE) build; \
	echo "== verify: dashboard build =="; $(MAKE) dashboard-build; \
	echo "== verify: docs build =="; $(MAKE) docs-build; \
	echo "== verify: sdk build =="; $(MAKE) sdk-build; \
	echo "== verify: benchmark smoke =="; $(MAKE) benchmark; \
	echo "== verify: security =="; $(MAKE) security; \
	echo "== verify: docker build =="; $(MAKE) docker-build; \
	if [ "$${TASKFLOW_INTEGRATION_TESTS:-0}" = "1" ]; then echo "== verify: integration =="; $(MAKE) integration; else echo "== verify: integration skipped (set TASKFLOW_INTEGRATION_TESTS=1 and TASKFLOW_DATABASE_URL)"; fi; \
	if [ "$${TASKFLOW_E2E:-0}" = "1" ]; then echo "== verify: e2e =="; $(MAKE) e2e; else echo "== verify: e2e skipped (set TASKFLOW_E2E=1 with running stack)"; fi; \
	echo "verify: PASS"
"

clean: ## Clean build artifacts
	rm -rf $(BIN_DIR) dist coverage.out coverage.html apps/dashboard/dist apps/docs/dist
