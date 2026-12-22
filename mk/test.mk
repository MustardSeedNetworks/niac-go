# =============================================================================
# Test Targets
# =============================================================================
#
# All testing targets:
#   - Unit tests (backend + frontend)
#   - Integration tests
#   - E2E tests (Playwright)
#   - Coverage reports
#
# =============================================================================

.PHONY: test test-all test-backend test-backend-quiet test-frontend test-frontend-quiet \
        test-hooks test-e2e test-e2e-ui test-e2e-install test-coverage check-stale-tests \
        validate-touched corpus-replay test-race verify-remote

# =============================================================================
# Main Test Targets
# =============================================================================

# check-stale-tests refuses to start while orphaned test binaries from an
# earlier run are still holding the machine. Go's -test.timeout cannot kill a
# binary stuck in a cgo call, so they accumulate silently and make every
# subsequent timing meaningless — see the script for what that cost once.
check-stale-tests:
	@./scripts/shared-check.sh stale-tests

test: check-git-hooks check-stale-tests ## Run unit tests (backend + frontend)
	@printf "$(BOLD)$(CYAN)┌─ Unit Tests ─────────────────────────────────────────────────────────────────┐$(RESET)\n"
	@printf "$(CYAN)│$(RESET) $(BOLD)[1/3]$(RESET) Backend (Go)                                                          $(CYAN)│$(RESET)\n"
	$(call timer-start,test-backend)
	@$(MAKE) --no-print-directory test-backend-quiet
	$(call timer-end,test-backend,Backend tests)
	@printf "$(CYAN)│$(RESET) $(BOLD)[2/3]$(RESET) Frontend (Vitest)                                                      $(CYAN)│$(RESET)\n"
	$(call timer-start,test-frontend)
	@$(MAKE) --no-print-directory test-frontend-quiet
	$(call timer-end,test-frontend,Frontend tests)
	@printf "$(CYAN)│$(RESET) $(BOLD)[3/3]$(RESET) Repository hooks                                                      $(CYAN)│$(RESET)\n"
	@$(MAKE) --no-print-directory test-hooks
	@printf "$(CYAN)└──────────────────────────────────────────────────────────────────────────────┘$(RESET)\n"

test-all: check-stale-tests ## Run ALL tests (unit + E2E)
	@printf "$(BOLD)$(CYAN)┌─ Full Test Suite ────────────────────────────────────────────────────────────┐$(RESET)\n"
	@printf "$(CYAN)│$(RESET) $(BOLD)[1/4]$(RESET) Backend unit tests                                                    $(CYAN)│$(RESET)\n"
	$(call timer-start,test-backend)
	@$(MAKE) --no-print-directory test-backend-quiet
	$(call timer-end,test-backend,Backend tests)
	@printf "$(CYAN)│$(RESET) $(BOLD)[2/4]$(RESET) Frontend unit tests                                                   $(CYAN)│$(RESET)\n"
	$(call timer-start,test-frontend)
	@$(MAKE) --no-print-directory test-frontend-quiet
	$(call timer-end,test-frontend,Frontend tests)
	@printf "$(CYAN)│$(RESET) $(BOLD)[3/4]$(RESET) Repository hooks                                                      $(CYAN)│$(RESET)\n"
	@$(MAKE) --no-print-directory test-hooks
	@printf "$(CYAN)│$(RESET) $(BOLD)[4/4]$(RESET) E2E tests (Playwright)                                                $(CYAN)│$(RESET)\n"
	$(call timer-start,test-e2e)
	@$(MAKE) --no-print-directory test-e2e
	$(call timer-end,test-e2e,E2E tests)
	@printf "$(CYAN)└──────────────────────────────────────────────────────────────────────────────┘$(RESET)\n"

# The inner loop: only what differs from origin/main. `make test` still runs
# once before the PR; see the script for the selection rules.
validate-touched: check-stale-tests ## Lint and test only what this branch changed
	@./scripts/validate-touched.py

# =============================================================================
# Backend Tests
# =============================================================================

test-backend: check-stale-tests ## Run Go tests with progress
	@printf "\n$(BOLD)🧪 Running backend tests...$(RESET)\n"
	@PKGS=$$(go list ./... | grep -v '/ui$$'); \
	PKG_COUNT=$$(echo "$$PKGS" | wc -l | tr -d ' '); \
	printf "   📦 Testing $$PKG_COUNT packages...\n\n"; \
	if command -v gotestsum > /dev/null 2>&1; then \
		gotestsum --format pkgname-and-test-fails -- -race -coverprofile=coverage.out $$PKGS; \
	else \
		go test -race -coverprofile=coverage.out $$PKGS; \
	fi
	@if [ -f coverage.out ]; then \
		COV=$$(go tool cover -func=coverage.out | grep total | awk '{print $$3}'); \
		printf "\n   📊 Coverage: %s\n" "$$COV"; \
	fi
	@printf "\n$(GREEN)✓ Backend tests complete$(RESET)\n"

test-backend-quiet:
	@PKGS=$$(go list ./... | grep -v '/ui$$'); \
	PKG_COUNT=$$(echo "$$PKGS" | wc -l | tr -d ' '); \
	printf "   Testing $$PKG_COUNT packages...\n"; \
	OUTPUT=$$(go test -race -coverprofile=coverage.out $$PKGS 2>&1); \
	STATUS=$$?; \
	echo "$$OUTPUT" | grep -E "^(ok|FAIL|---)"; \
	if [ $$STATUS -ne 0 ]; then \
		echo ""; \
		echo "$$OUTPUT" | grep -v -E "^(ok|FAIL|---)" | tail -60; \
		exit $$STATUS; \
	fi
	@if [ -f coverage.out ]; then \
		COV=$$(go tool cover -func=coverage.out | grep total | awk '{print $$3}'); \
		printf "   📊 Coverage: %s\n" "$$COV"; \
	fi

# The race detector as CI runs it: the three scripts/race-shard.sh slices, one
# after another. The packages that start every shipped pack (daemon, api,
# scenario, acceptance/linklive, protocols) take 150-300 s each under -race on a
# 4-vCPU CI runner; `go test -race ./...` on a laptop runs them all at once and
# they outlast go test's 10-minute per-binary default. Sharding keeps them from
# competing with each other, and RACE_TIMEOUT is the hang detector for one
# package binary, not a speed budget.
RACE_TIMEOUT ?= 20m

test-race: check-stale-tests ## Run the race detector in CI's three shards
	@for shard in 1 2 3; do \
		printf "$(BOLD)race shard $$shard/3$(RESET)\n"; \
		./scripts/race-shard.sh $$shard -timeout $(RACE_TIMEOUT) || exit 1; \
	done

# Runs the race shards and the browser E2E suite on HOST from this worktree's
# files (committed or not), before a big PR. CI stays the authority; this is
# for changes the laptop cannot carry. HOST needs Go, Node and libpcap-dev.
verify-remote: ## Race + E2E on HOST (ssh target), e.g. HOST=dev-srv-ubuntu
ifndef HOST
	$(error HOST is required, e.g. make verify-remote HOST=dev-srv-ubuntu)
endif
	@./scripts/verify-remote.sh $(HOST)

# =============================================================================
# Frontend Tests
# =============================================================================

test-frontend: ## Run frontend tests with progress
	@printf "\n$(BOLD)🧪 Running frontend tests...$(RESET)\n"
	@STORY_COUNT=$$(find $(UI_DIR)/src -name "*.test.ts" -o -name "*.test.tsx" 2>/dev/null | wc -l | tr -d ' '); \
	printf "   📦 Running $$STORY_COUNT test files...\n\n"
	@cd $(UI_DIR) && npm test
	@printf "\n$(GREEN)✓ Frontend tests complete$(RESET)\n"

test-frontend-quiet:
	@STORY_COUNT=$$(find $(UI_DIR)/src -name "*.test.ts" -o -name "*.test.tsx" 2>/dev/null | wc -l | tr -d ' '); \
	printf "   Running $$STORY_COUNT test files...\n"; \
	OUTPUT=$$(cd $(UI_DIR) && npm test 2>&1); \
	STATUS=$$?; \
	echo "$$OUTPUT" | grep -E "(PASS|FAIL|Tests:)"; \
	if [ $$STATUS -ne 0 ]; then \
		echo ""; \
		echo "$$OUTPUT" | tail -60; \
		exit $$STATUS; \
	fi

test-hooks: ## Run repository script regression tests
	@./scripts/tests/git-hooks-test.sh
	@./scripts/tests/pre-commit-config-test.sh
	@./scripts/tests/release-content-integrity-test.sh
	@./scripts/tests/package-firewall-ownership-test.sh
	@./scripts/tests/file-size-gate-test.sh
	@./scripts/tests/gitleaks-config-test.sh

# =============================================================================
# Recording corpus replay
# =============================================================================

# Replays niac-demo-catalog's qualified SNMP recordings through the walk
# readers and agent and fails on any recording that no longer reproduces the
# receipt it qualified with. The recordings are not in this repo, so the
# target skips cleanly without a catalog checkout. See docs/CORPUS_REPLAY.md.
CORPUS_REPLAY_CATALOG ?= $(or $(NIAC_DEMO_CATALOG_DIR),.catalog/niac-demo-catalog)
CORPUS_REPLAY_OUT ?= build/corpus-replay

corpus-replay: ## Replay the qualified SNMP recording corpus (skips without a catalog)
	@mkdir -p "$(CORPUS_REPLAY_OUT)"
	@go run ./cmd/niac-corpus-replay -catalog "$(CORPUS_REPLAY_CATALOG)" -skip-missing -smoke \
		-out "$(CORPUS_REPLAY_OUT)/results.jsonl" -summary "$(CORPUS_REPLAY_OUT)/summary.json"

# =============================================================================
# Acceptance (shipped binary)
# =============================================================================

# The acceptance suite drives a built artifact as a subprocess, so it sees the
# embedded UI, the version ldflags, the TLS listener and the auth middleware —
# none of which exist in a package test that links the daemon in. `build` is a
# prerequisite because a stale binary would report on the wrong tree; point
# NIAC_ACCEPTANCE_BINARY at a downloaded release to check one of those instead.
test-acceptance: build ## Drive the built binary through its authenticated API
	@echo ""
	@echo "🔌 Running acceptance tests against ./$(BINARY_NAME)..."
	@NIAC_ACCEPTANCE_BINARY="$(CURDIR)/$(BINARY_NAME)" \
		go test -tags acceptance ./internal/acceptance/harness/... -count=1
	@echo ""
	@echo "✅ Acceptance tests complete"

# =============================================================================
# E2E Tests
# =============================================================================

test-e2e: build ## Build and run frontend E2E tests against the HTTPS daemon
	@echo ""
	@echo "🎭 Running E2E tests (Playwright)..."
	@E2E_COUNT=$$(find $(UI_DIR)/e2e -name "*.spec.ts" 2>/dev/null | wc -l | tr -d ' '); \
	echo "   📦 Running $$E2E_COUNT spec files..."
	@echo ""
	@cd $(UI_DIR) && npm run test:e2e
	@cd $(UI_DIR) && npm run test:e2e:auth
	@echo ""
	@echo "✅ E2E tests complete"

test-e2e-ui: ## Run E2E tests with Playwright UI
	@echo "🎭 Starting Playwright UI mode..."
	cd $(UI_DIR) && npx playwright test --ui

test-e2e-install: ## Install Playwright browsers
	cd $(UI_DIR) && npx playwright install --with-deps chromium webkit

# =============================================================================
# Coverage
# =============================================================================

test-coverage: ## Generate coverage report
	@PKGS=$$(go list ./... | grep -v '/ui$$'); \
	go test -race -coverprofile=coverage.out $$PKGS
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"
