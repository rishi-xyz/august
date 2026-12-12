# August: root task runner. `make help` lists targets.
# Every check that CI runs is reachable from `make check` (rule R5).
SHELL := /usr/bin/env bash
.SHELLFLAGS := -euo pipefail -c
.DEFAULT_GOAL := help

GO_MODULES := backend runner
BIN := $(CURDIR)/bin
export NEXT_TELEMETRY_DISABLED := 1
GOLANGCI := $(BIN)/golangci-lint
OAPI := $(BIN)/oapi-codegen
CODEINDEX := $(BIN)/codeindex
# Go dev tools are pinned in tools/go.mod (outside the workspace) and built into ./bin.
GO_TOOLS := github.com/golangci/golangci-lint/v2/cmd/golangci-lint mvdan.cc/gofumpt \
	github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen
# Generated from api/openapi.yaml; committed, never edited by hand.
GENERATED := backend/internal/api/api.gen.go runner/client/client.gen.go packages/shared/src/api/schema.d.ts

.PHONY: help
help: ## List targets
	@grep -hE '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

.PHONY: setup
setup: ## One-time setup after cloning
	scripts/setup.sh

.PHONY: tools
tools: $(GOLANGCI) $(CODEINDEX) ## Build pinned Go dev tools into ./bin

$(GOLANGCI) $(OAPI) &: tools/go.mod tools/go.sum
	GOWORK=off go -C tools build -o $(BIN)/ $(GO_TOOLS)

$(CODEINDEX): tools/go.mod tools/go.sum $(wildcard tools/cmd/codeindex/*.go)
	GOWORK=off go -C tools build -o $(BIN)/ ./cmd/codeindex

## ---- checks -------------------------------------------------------------

.PHONY: check
check: check-docs check-markers gen-check index-check lint-go lint-tools lint-ts ## Run every check CI runs
	@echo "check: ok"

.PHONY: check-docs
check-docs: ## Fail on broken relative links in docs
	scripts/check-links.sh

.PHONY: check-markers
check-markers: ## Enforce TODO(owner, #issue) marker format
	scripts/checks/todo-format.sh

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
gen: tools node_modules ## Regenerate code from api/openapi.yaml
	cd backend/internal/api && $(OAPI) -config oapi-codegen.yaml ../../../api/openapi.yaml
	cd runner/client && $(OAPI) -config oapi-codegen.yaml ../../api/openapi.yaml
	pnpm --filter @august/shared gen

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

## ---- tests --------------------------------------------------------------

.PHONY: test
test: test-go test-ts ## Run all tests

.PHONY: test-go
test-go: ## Go tests with the race detector
	go test -race $(addprefix ./,$(addsuffix /...,$(GO_MODULES)))

.PHONY: test-ts
test-ts: node_modules ## TS tests (Vitest)
	pnpm -r --if-present test

## ---- build --------------------------------------------------------------

.PHONY: build
build: ## Build Go binaries into ./bin
	go build -o $(BIN)/ ./backend/cmd/... ./runner/cmd/...
