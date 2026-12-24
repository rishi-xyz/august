# August: root task runner. `make help` lists targets.
# `make check test` is what pre-commit and CI run (rule R5). CI also runs
# `make security`, which needs network access for vulnerability databases.
SHELL := /usr/bin/env bash
.SHELLFLAGS := -euo pipefail -c
.DEFAULT_GOAL := help

GO_MODULES := backend runner
BIN := $(CURDIR)/bin
export NEXT_TELEMETRY_DISABLED := 1
GOLANGCI := $(BIN)/golangci-lint
OAPI := $(BIN)/oapi-codegen
CODEINDEX := $(BIN)/codeindex
ACTIONLINT := $(BIN)/actionlint
GITLEAKS := $(BIN)/gitleaks
GOVULNCHECK := $(BIN)/govulncheck
OSV := $(BIN)/osv-scanner
SQLC := $(BIN)/sqlc
# Go dev tools are pinned in tools/*/go.mod (outside the workspace) and built into ./bin.
# Tools with clashing dependencies get their own module (tools/scan, tools/actionlint).
GO_TOOLS := github.com/golangci/golangci-lint/v2/cmd/golangci-lint mvdan.cc/gofumpt \
	github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen
SCAN_TOOLS := github.com/zricethezav/gitleaks/v8 golang.org/x/vuln/cmd/govulncheck \
	github.com/google/osv-scanner/v2/cmd/osv-scanner
# Generated from api/openapi.yaml and the store's SQL; committed, never edited by hand.
GENERATED := backend/internal/api/api.gen.go runner/client/client.gen.go packages/shared/src/api/schema.d.ts \
	backend/internal/store/*.gen.go apps/web/public/schemas/august.json

.PHONY: help
help: ## List targets
	@grep -hE '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

.PHONY: setup
setup: ## One-time setup after cloning
	scripts/setup.sh

.PHONY: tools
tools: $(GOLANGCI) $(CODEINDEX) $(ACTIONLINT) $(GITLEAKS) $(SQLC) ## Build pinned Go dev tools into ./bin

$(GOLANGCI) $(OAPI) &: tools/go.mod tools/go.sum
	GOWORK=off go -C tools build -o $(BIN)/ $(GO_TOOLS)

$(CODEINDEX): tools/go.mod tools/go.sum $(wildcard tools/cmd/codeindex/*.go)
	GOWORK=off go -C tools build -o $(BIN)/ ./cmd/codeindex

$(GITLEAKS) $(GOVULNCHECK) $(OSV) &: tools/scan/go.mod tools/scan/go.sum
	GOWORK=off go -C tools/scan build -o $(BIN)/ $(SCAN_TOOLS)

# sqlc needs cgo (its Postgres parser) and a large dependency graph, so it has its own module.
$(SQLC): tools/sqlc/go.mod tools/sqlc/go.sum
	GOWORK=off go -C tools/sqlc build -o $(BIN)/ github.com/sqlc-dev/sqlc/cmd/sqlc

$(ACTIONLINT): tools/actionlint/go.mod tools/actionlint/go.sum
	GOWORK=off go -C tools/actionlint build -o $(BIN)/ github.com/rhysd/actionlint/cmd/actionlint

## ---- checks -------------------------------------------------------------

.PHONY: check
check: check-docs check-markers check-secrets gen-check index-check lint-go lint-tools lint-ts lint-dupes lint-ci ## Run every offline check
	@echo "check: ok"

.PHONY: check-docs
check-docs: ## Fail on broken relative links in docs
	scripts/check-links.sh

.PHONY: check-markers
check-markers: ## Enforce TODO(owner, #issue) marker format
	scripts/checks/todo-format.sh

.PHONY: check-secrets
check-secrets: tools ## Scan git history and staged changes for secrets (gitleaks)
	$(GITLEAKS) git --no-banner --redact --log-level warn .
	$(GITLEAKS) git --no-banner --redact --log-level warn --pre-commit --staged .

.PHONY: lint-dupes
lint-dupes: node_modules ## Fail on copy-pasted code (rule R2, jscpd)
	pnpm exec jscpd --silent . || { pnpm exec jscpd . | tail -40; exit 1; }

.PHONY: lint-ci
lint-ci: tools ## Lint GitHub workflows (actionlint)
	$(ACTIONLINT)

# shellcheck is not a Go tool, so it is not pinned in tools/: CI uses Ubuntu's
# (job `action`). Locally, install it to run this target.
.PHONY: lint-sh
lint-sh: ## Lint the GitHub Action's shell scripts (shellcheck)
	@command -v shellcheck > /dev/null || { echo "lint-sh: shellcheck is not installed" >&2; exit 1; }
	shellcheck action/run.sh action/test/run_test.sh

.PHONY: lint-go
lint-go: tools ## Lint + format-check every Go module (zero warnings)
	@for m in $(GO_MODULES); do echo "lint $$m"; (cd $$m && $(GOLANGCI) run ./... && $(GOLANGCI) fmt --diff ./...); done

.PHONY: lint-tools
lint-tools: tools ## Lint + test the repo's own Go tooling (tools/ module)
	cd tools && GOWORK=off $(GOLANGCI) run ./cmd/... && GOWORK=off $(GOLANGCI) fmt --diff ./cmd/... && GOWORK=off go test ./cmd/...

.PHONY: fmt
fmt: tools ## Format all code in place
	@for m in $(GO_MODULES); do (cd $$m && $(GOLANGCI) fmt ./...); done

.PHONY: lint-ts
lint-ts: node_modules ## Lint, typecheck and format-check every TS package (zero warnings)
	pnpm -r --if-present lint
	pnpm -r --if-present typecheck
	pnpm -r --if-present format:check

node_modules: pnpm-lock.yaml
	pnpm install --frozen-lockfile
	@touch node_modules

## ---- code generation ----------------------------------------------------

.PHONY: gen
gen: tools node_modules ## Regenerate code from api/openapi.yaml, the store's SQL and runner/config
	cd backend/internal/api && $(OAPI) -config oapi-codegen.yaml ../../../api/openapi.yaml
	cd backend/internal/store && $(SQLC) generate && $(SQLC) vet
	cd runner/client && $(OAPI) -config oapi-codegen.yaml ../../api/openapi.yaml
	pnpm --filter @august/shared gen
	mkdir -p apps/web/public/schemas
	cd runner && go run ./config/cmd/schemagen config ../apps/web/public/schemas/august.json

.PHONY: gen-check
gen-check: gen ## Fail if generated code is stale
	@git diff --exit-code -- $(GENERATED) || { echo "gen-check: generated code is stale; run 'make gen' and commit" >&2; exit 1; }
	@test -z "$$(git ls-files --others --exclude-standard -- $(GENERATED))" || { echo "gen-check: untracked generated files; commit them" >&2; exit 1; }

## ---- code index (R1) -----------------------------------------------------

.PHONY: index
index: tools node_modules ## Regenerate .docs/agent/code-index/index.md
	scripts/code-index/generate.sh

.PHONY: index-check
index-check: index ## Fail if the code index is stale
	@git diff --exit-code -- .docs/agent/code-index/index.md || { echo "index-check: code index is stale; run 'make index' and commit" >&2; exit 1; }

## ---- security (network) ---------------------------------------------------

.PHONY: security
security: $(GOVULNCHECK) $(OSV) ## Known-vulnerability scan of Go and JS dependencies
	@for m in $(GO_MODULES); do echo "govulncheck $$m"; (cd $$m && $(GOVULNCHECK) ./...); done
	$(OSV) scan source --lockfile pnpm-lock.yaml $(addprefix --lockfile ,$(addsuffix /go.mod,$(GO_MODULES)))

## ---- tests --------------------------------------------------------------

.PHONY: test
test: test-go test-ts test-action ## Run all tests

.PHONY: test-action
test-action: ## Test the GitHub Action's step against a local CLI build (offline)
	action/test/run_test.sh

.PHONY: test-go
test-go: ## Go tests with the race detector
	go test -race $(addprefix ./,$(addsuffix /...,$(GO_MODULES)))

# The security scanners' real images (~3 GB together; osv-scanner also needs
# api.osv.dev), so they are not part of `make test`. Remove the images after.
.PHONY: test-scanners
test-scanners: ## Run the security scanners' images end to end (pulls ~3 GB)
	AUGUST_TEST_SCANNERS=1 go test -race -count=1 -run 'TestStaticScanners|TestZAP$$' ./runner/security/

.PHONY: test-ts
test-ts: node_modules browsers ## TS tests (Vitest)
	pnpm -r --if-present test

# The agent's tests drive a real browser. Installs the headless Chromium that
# matches the agent's pinned Playwright (a no-op once installed). CI sets
# PLAYWRIGHT_DEPS=--with-deps to add the system libraries too.
.PHONY: browsers
browsers: node_modules ## Install the browser the agent's tests use
	pnpm --filter @august/agent exec playwright install --only-shell $(PLAYWRIGHT_DEPS) chromium

## ---- local services (deploy/compose) --------------------------------------

COMPOSE := docker compose --env-file .env -f deploy/compose/docker-compose.yml

.env:
	cp .env.example .env
	@echo "env: created .env from .env.example"

.PHONY: env
env: .env ## Create .env from .env.example if it is missing (never overwrites)

.PHONY: services-up
services-up: .env ## Start Postgres, SeaweedFS (S3) and Mailpit; wait until healthy
	$(COMPOSE) up -d --wait
	$(COMPOSE) run --rm seaweedfs-init

.PHONY: migrate
migrate: .env ## Apply database migrations to the local Postgres
	scripts/with-env.sh go run ./backend/cmd/migrate

.PHONY: dev
dev: services-up ## Run August locally with live reload: services, api, worker, web (Ctrl-C stops)
	scripts/with-env.sh scripts/dev.sh

.PHONY: services-down
services-down: ## Stop local services, keep their data
	$(COMPOSE) down

.PHONY: services-reset
services-reset: ## Stop local services and delete their data volumes
	$(COMPOSE) down --volumes

## ---- build --------------------------------------------------------------

.PHONY: build
build: ## Build Go binaries into ./bin
	go build -o $(BIN)/ ./backend/cmd/... ./runner/cmd/...

## ---- release (runner CLI, Apache-2.0) ---------------------------------------
# Publishing happens only in .github/workflows/release.yml on a v* tag.

.PHONY: release
release: ## Build reproducible runner CLI binaries + checksums into dist/ (VERSION=v1.2.3)
	scripts/release.sh repro $(VERSION)

.PHONY: release-images
release-images: ## Build the runner and agent images for this arch from dist/ (VERSION=v1.2.3; no push)
	scripts/release.sh images $(VERSION)
