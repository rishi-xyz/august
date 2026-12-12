# August: root task runner. `make help` lists targets.
# Every check that CI runs is reachable from `make check` (rule R5).
SHELL := /usr/bin/env bash
.SHELLFLAGS := -euo pipefail -c
.DEFAULT_GOAL := help

GO_MODULES := backend runner
BIN := $(CURDIR)/bin
export NEXT_TELEMETRY_DISABLED := 1
GOLANGCI := $(BIN)/golangci-lint
# Go dev tools are pinned in tools/go.mod (outside the workspace) and built into ./bin.
GO_TOOLS := github.com/golangci/golangci-lint/v2/cmd/golangci-lint mvdan.cc/gofumpt

.PHONY: help
help: ## List targets
	@grep -hE '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

.PHONY: setup
setup: ## One-time setup after cloning
	scripts/setup.sh

.PHONY: tools
tools: $(GOLANGCI) ## Build pinned Go dev tools into ./bin

$(GOLANGCI): tools/go.mod tools/go.sum
	GOWORK=off go -C tools build -o $(BIN)/ $(GO_TOOLS)

## ---- checks -------------------------------------------------------------

.PHONY: check
check: check-docs check-markers lint-go lint-ts ## Run every check CI runs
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
