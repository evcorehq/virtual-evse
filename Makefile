# This Makefile is shared by every Go repository of the evcore engine. Keep
# the copies the same: the module path comes from go.mod, and a test
# target runs nothing in a repository that has no test of its kind.

MODULE := $(shell go list -m)
NAME := $(notdir $(MODULE))
DATE := $(shell date +%Y)
# A number of inputs, because Go can fail without a reason when a time ends
# (https://github.com/golang/go/issues/75804).
FUZZ_TIME ?= 100000x
FUZZPROCS ?= 4
BENCH_TIME ?= 1s
# Bash with pipefail, so a test run piped to tee still fails the target.
SHELL := /bin/bash
.SHELLFLAGS := -o pipefail -c
# Coverage floors of docs/testing.md section 8, per package, all levels.
COVER_FLOOR ?= 70
COVER_FLOOR_CMD ?= 50
# Packages held to no floor: test helpers, scripts and generated code.
# vevseapi holds only the code buf generates and its doc.go.
COVER_SKIP ?= /internal/testutil$$|/scripts(/|$$)|/gen(/|$$)|/vevseapi$$
# Test tooling from github.com/evcorehq/testkit, at one version.
TESTKIT_VERSION ?= latest
COVERFLOOR ?= go run github.com/evcorehq/testkit/cmd/coverfloor@$(TESTKIT_VERSION)
TESTLEVELS ?= go run github.com/evcorehq/testkit/cmd/testlevels@$(TESTKIT_VERSION)
# pkgreadme writes and checks the README of each package.
PKGREADME_VERSION ?= v0.0.0-20261228164303-c4f7300aeef0
PKGREADME ?= go run github.com/evcorehq/testkit/cmd/pkgreadme@$(PKGREADME_VERSION)
# markdownlint-cli version for lint-md, the same as in CI.
MARKDOWNLINT_VERSION ?= 0.45.0

##@ Helpers
help: ## Display this help message, listing all available targets and their descriptions.
	@awk 'BEGIN {FS = ":.*##"; printf "\n\033[1;34m$(NAME)\033[0m\tCopyright (c) ${DATE} Alexis Sanchez\n \n\033[1;32mUsage:\033[0m\n  make \033[1;34m<target>\033[0m\n"} /^[a-zA-Z_-]+:.*?##/ { printf "  \033[1;34m%-18s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1;33m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

##@ Build
build: ## Compile every package, and every command under ./cmd into bin/.
	@go build ./...
	@if [ -d cmd ]; then mkdir -p bin && go build -o bin/ ./cmd/...; fi

##@ Testing (docs/testing.md)
test: test-coverage test-fuzz ## Every level but bench and e2e: the coverage run, then the fuzzers.

check: lint lint-readmes test-unit test-functional test-integration build ## Lint, unit, functional and integration tests, and build: what CI checks.

test-unit: ## Unit tests only (*_test.go, -tags=unit). No Docker.
	@echo -e "\n--- \033[1;32mUnit tests\033[0m ---"
	@go test -mod=readonly -count=1 -tags=unit ./...

test-functional: ## Functional tests only (*_functional_test.go, -tags=functional). No Docker.
	@echo -e "\n--- \033[1;32mFunctional tests\033[0m ---"
	@go test -mod=readonly -count=1 -tags=functional ./...

test-integration: ## Integration tests only (*_integration_test.go, -tags=integration). Needs Docker.
	@echo -e "\n--- \033[1;32mIntegration tests\033[0m ---"
	@TESTDB_REQUIRE_DOCKER=1 go test -mod=readonly -count=1 -tags=integration ./...

test-race: ## Every level under the race detector. Integration tests skip without Docker.
	@echo -e "\n--- \033[1;32mRace detector\033[0m ---"
	@go test -mod=readonly -race -count=1 ./...

test-coverage: ## Every level once, under -race, each package held to COVER_FLOOR (cmd/* to COVER_FLOOR_CMD). Needs Docker.
	@echo -e "\n--- \033[1;32mCoverage\033[0m ---"
	@mkdir -p reports
	@TESTDB_REQUIRE_DOCKER=1 go test -mod=readonly -race -count=1 -covermode=atomic \
		-coverprofile=reports/coverage.out ./... | tee reports/test.txt
	@$(COVERFLOOR) -floor $(COVER_FLOOR) -cmd-floor $(COVER_FLOOR_CMD) -skip '$(COVER_SKIP)' reports/test.txt

test-coverage-html: test-coverage ## Write the coverage report to reports/coverage.html.
	@go tool cover -html=reports/coverage.out -o reports/coverage.html
	@echo "Coverage report: reports/coverage.html"

test-example: ## Run the runnable examples (Example functions) only.
	@echo -e "\n--- \033[1;32mExamples\033[0m ---"
	@go test -mod=readonly -count=1 -run '^Example' ./...

test-fuzz: ## Run each fuzz target for FUZZ_TIME (default 100000x, inputs), one at a time.
	@echo -e "\n--- \033[1;32mFuzz\033[0m ---"
	@pkgs="$$(go list ./...)" || exit 1; \
	for pkg in $$pkgs; do \
		targets="$$(go test -list '^Fuzz' "$$pkg")" || { echo "$$targets"; exit 1; }; \
		for target in $$(grep '^Fuzz' <<<"$$targets"); do \
			echo ">>> $$pkg $$target"; \
			GOMAXPROCS=$(FUZZPROCS) go test -run '^$$' -fuzz="^$$target\$$" -fuzztime=$(FUZZ_TIME) -parallel=2 "$$pkg" || exit $$?; \
		done; \
	done

test-bench: ## Run the benchmarks for BENCH_TIME (default 1s) into reports/bench.txt. Never part of test.
	@echo -e "\n--- \033[1;32mBenchmarks\033[0m ---"
	@mkdir -p reports
	@go test -mod=readonly -run '^$$' -bench=. -benchtime=$(BENCH_TIME) -benchmem ./... | tee reports/bench.txt

test-scripts: ## Run the bats tests of the shell scripts (scripts and rig). Needs bats.
	@echo -e "\n--- \033[1;32mScript tests\033[0m ---"
	@bats scripts rig

##@ API changes
API_BASE ?= origin/main
APIDIFF ?= go run golang.org/x/exp/cmd/apidiff@latest
GORELEASE ?= go run golang.org/x/exp/cmd/gorelease@latest

api-diff: ## List exported API changes compared with API_BASE (a git ref, default origin/main). Reports only.
	@mkdir -p reports
	@git worktree remove --force reports/api-base >/dev/null 2>&1 || true
	@git worktree add --quiet --detach reports/api-base $(API_BASE) || exit $$?; \
	if [ ! -f reports/api-base/go.mod ]; then \
		echo "$(API_BASE) has no go.mod, so it has no API to compare with."; \
		git worktree remove --force reports/api-base; \
		exit 0; \
	fi; \
	(cd reports/api-base && $(APIDIFF) -m -w ../api-base.export $(MODULE)); \
	status=$$?; \
	if [ $$status -eq 0 ]; then $(APIDIFF) -m reports/api-base.export $(MODULE); status=$$?; fi; \
	git worktree remove --force reports/api-base; \
	exit $$status

release-check: ## List exported API changes since the latest release and suggest the next version. Reports only.
	@$(GORELEASE)

##@ Code Style and Static Analysis
lint: ## Run golangci-lint (it includes staticcheck), go vet and the test-levels check. Fails on any finding.
	@mkdir -p reports
	@golangci-lint --config golangci.yml run ./...; \
	status=$$?; cat reports/golangci-lint.txt; exit $$status
	@go vet ./...
	@GOOS=linux GOARCH=386 go vet ./...
	@$(TESTLEVELS) .

lint-levels: ## Check that each test file belongs to one test level (docs/testing.md section 4).
	@$(TESTLEVELS) .

lint-readmes: ## Check that the README of each package matches its Go comments and examples.
	@$(PKGREADME) -check .

lint-md: ## Run markdownlint (MARKDOWNLINT_VERSION, needs npx) on every Markdown file. Fails on any finding.
	@npx --yes markdownlint-cli@$(MARKDOWNLINT_VERSION) --config .markdownlint.json --ignore node_modules --ignore reports '**/*.md'

format: ## Format Go code to maintain consistent styling across the codebase.
	@rg --files -g '*.go' | xargs gci write
	@rg --files -g '*.go' | xargs gofumpt -l -w
	@rg --files -g '*.go' | xargs golines -w
	@gofmt -w .

##@ Documentation
readmes: ## Write the README of each package inside the module from its Go comments and examples.
	@$(PKGREADME) .

pkgsite: ## Start a local pkgsite server to browse Go documentation interactively.
	@echo "Stopping any running pkgsite processes..."
	@pkill pkgsite || true
	@echo "Launching pkgsite in the background..."
	@nohup pkgsite -http=:8080 . > /dev/null 2>&1 &
	@echo "pkgsite server started. Open http://localhost:8080/$(MODULE)"

##@ Protos
# buf and the protoc plugins are build tools, not dependencies, so they are
# pinned here and installed into ./bin, as in evcorehq/ocppapi.
# PROTOC_GEN_GO_VERSION must match the google.golang.org/protobuf version in
# go.mod.
BUF_VERSION ?= v1.76.0
PROTOC_GEN_GO_VERSION ?= v1.36.12
PROTOC_GEN_GO_GRPC_VERSION ?= v1.6.2
PROTO_BIN := $(CURDIR)/bin
# The git ref that proto-check compares the protos with, for buf breaking.
# Empty skips that check.
PROTO_BASE ?=

proto-tools: ## Install buf, protoc-gen-go and protoc-gen-go-grpc, at the pinned versions, into ./bin.
	@GOBIN=$(PROTO_BIN) go install github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION)
	@GOBIN=$(PROTO_BIN) go install google.golang.org/protobuf/cmd/protoc-gen-go@$(PROTOC_GEN_GO_VERSION)
	@GOBIN=$(PROTO_BIN) go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@$(PROTOC_GEN_GO_GRPC_VERSION)

proto: proto-tools ## Lint the protos and generate the Go code. Commit the result.
	@PATH="$(PROTO_BIN):$$PATH" buf lint
	@PATH="$(PROTO_BIN):$$PATH" buf generate

proto-check: proto-tools ## Lint the protos, check the generated code is up to date, and run buf breaking against PROTO_BASE.
	@PATH="$(PROTO_BIN):$$PATH" bash scripts/proto-check.sh $(PROTO_BASE)

.PHONY: proto-tools proto proto-check

.PHONY: help build test check test-unit test-functional test-integration test-race test-coverage test-coverage-html test-example test-fuzz test-bench test-scripts api-diff release-check lint lint-levels lint-readmes lint-md format readmes pkgsite
