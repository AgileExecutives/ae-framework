SHELL := /bin/bash

MODULES := serverbase server-test shared-modules/audit shared-modules/booking shared-modules/calendar \
	shared-modules/documents shared-modules/invoice shared-modules/invoice_number \
	shared-modules/organization shared-modules/pdf shared-modules/saas-base \
	shared-modules/settings shared-modules/static

.PHONY: all build-all root-build staticcheck test test-backend test-api-client \
	test-unit test-component test-integration test-e2e unit integration check-node \
	run-server-test smoke-server-test clean help

all: build-all

check-node:
	@node -e 'const major = Number(process.versions.node.split(".")[0]); if (major < 26) { console.error("Node 26 or newer required (current: " + process.versions.node + ")"); process.exit(1); }'

help:
	@printf "Available targets:\n"
	@printf "  build-all       Build each module listed in go.work\n"
	@printf "  root-build      Run 'go build ./...' from repository root\n"
	@printf "  staticcheck     Run staticcheck for each module\n"
	@printf "  test            Run backend, API client, frontend, and e2e tests\n"
	@printf "  test-backend    Run Go tests for every module\n"
	@printf "  test-api-client Run API client tests\n"
	@printf "  test-unit       Run frontend unit tests\n"
	@printf "  test-component  Run frontend component tests\n"
	@printf "  test-integration Run frontend integration tests\n"
	@printf "  test-e2e        Run frontend Playwright tests\n"
	@printf "  run-server-test Build and run server-test binary\n"
	@printf "  smoke-server-test Build and smoke-test server-test\n"
	@printf "  clean           Remove local build artifacts\n"
	@printf "  swagger         Generate Swagger docs for serverbase and shared-modules\n"

.PHONY: swagger

SWAG_DIRS := serverbase shared-modules/audit shared-modules/booking shared-modules/calendar \
	shared-modules/documents shared-modules/invoice shared-modules/invoice_number \
	shared-modules/organization shared-modules/pdf shared-modules/saas-base \
	shared-modules/settings shared-modules/static

swagger:
	@echo "Generating swagger docs via scripts/generate-swagger.sh"
	@./scripts/generate-swagger.sh

build-all:
	@set -e; \
	for d in $(MODULES); do \
			echo "=== Building $$d ==="; \
			(cd "$$d" && go mod tidy && go build ./...) || { echo "BUILD FAILED: $$d"; exit 1; }; \
		done; \
	echo "ALL BUILDS SUCCEEDED"

root-build:
	@$(MAKE) build-all

staticcheck:
	@GOPATH=$(shell go env GOPATH) && SC=$$GOPATH/bin/staticcheck || SC=staticcheck; \
	for d in $(MODULES); do \
		echo "--- staticcheck $$d ---"; \
		(cd "$$d" && $$SC ./...) || true; \
	done

test-backend: check-node
	@set -e; \
	for d in $(MODULES); do \
		echo "=== Testing $$d ==="; \
		(cd "$$d" && go test ./...) || { echo "TEST FAILED: $$d"; exit 1; }; \
	done; \
	echo "ALL TESTS SUCCEEDED"

test-api-client: check-node
	@echo "=== Running API client tests ==="
	cd api-client-test && npm ci && npm test -- --run

test-unit: check-node
	@echo "=== Running frontend unit tests ==="
	cd api-client-test && npm ci && npm run buildOnly
	cd core-frontend && npm ci && npm run test:unit -- --run

test-component: check-node
	@echo "=== Running frontend component tests ==="
	cd api-client-test && npm ci && npm run buildOnly
	cd core-frontend && npm ci && npm run test:component

test-integration: check-node
	@echo "=== Running frontend integration tests ==="
	cd api-client-test && npm ci && npm run buildOnly
	cd core-frontend && npm ci && npm run test:integration

test-e2e: check-node
	@echo "=== Running frontend Playwright e2e tests ==="
	cd api-client-test && npm ci && npm run buildOnly
	cd core-frontend && npm ci && npx playwright install chromium && npm run test:e2e

test: test-backend test-api-client test-unit test-component test-integration test-e2e

unit:
	@set -e; \
	export MOCK_EMAIL=true; \
	for d in $(MODULES); do \
		echo "=== Unit testing $$d (short) ==="; \
		(cd "$$d" && go test -short ./...) || { echo "UNIT TEST FAILED: $$d"; exit 1; }; \
	done; \
	echo "ALL UNIT TESTS SUCCEEDED"

run-server-test:
	@echo "Building and running server-test"; \
	(cd server-test && go build -o server-test-bin . && ./server-test-bin)

smoke-server-test:
	@set -euo pipefail; \
	cd server-test; \
	go build -o server-test-smoke-bin .; \
	PORT=18081 SERVER_ADDR=:18081 USE_IN_MEMORY_DB=true MOCK_EMAIL=true RATE_LIMIT_ENABLED=false FEATURE_EMAIL_VERIFICATION=false \
		./server-test-smoke-bin >/tmp/ae-server-smoke.log 2>&1 & \
	server_pid=$$!; \
	cleanup() { kill $$server_pid 2>/dev/null || true; wait $$server_pid 2>/dev/null || true; rm -f server-test-smoke-bin; }; \
	trap cleanup EXIT; \
	for attempt in $$(seq 1 30); do \
		if curl --fail --silent --show-error http://127.0.0.1:18081/api/v1/health >/dev/null; then \
			echo "server-test smoke test passed"; \
			exit 0; \
		fi; \
		sleep 1; \
	done; \
	cat /tmp/ae-server-smoke.log >&2; \
	echo "server-test smoke test failed" >&2; \
	exit 1

integration:
	@set -e; \
	for d in $(MODULES); do \
		echo "=== Integration testing $$d ==="; \
		(cd "$$d" && go test ./...) || { echo "INTEGRATION TEST FAILED: $$d"; exit 1; }; \
	done; \
	echo "=== Running HURL integration tests (CI runner) ==="; \
	./server-test/run-hurl-ci.sh || { echo "HURL TESTS FAILED"; exit 1; }; \
	echo "ALL INTEGRATION TESTS SUCCEEDED"

clean:
	@echo "Cleaning build artifacts..."; \
	rm -f server-test/server-test-bin
