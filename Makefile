# Game Shed task runner.

GITLEAKS ?= gitleaks

.PHONY: dev test test-games test-e2e lint generate migrate seed standards

dev: ## run the server on http://localhost:8080
	go run .

test: ## Go tests, then the game tests
	go test ./...
	$(MAKE) test-games

test-games: ## each game's own proof that it still plays as its SPEC.md says
	node mothtoaflame/test/solver.js --quick
	node shedgolf/test/golfbot.js --quick
	node duckface/test/run.js

test-e2e: ## Playwright: from the shed into every game, desktop and phone
	test -d e2e/node_modules || npm --prefix e2e ci
	cd e2e && npx playwright test

lint: ## go vet, gofmt and gitleaks
	go vet ./...
	@out="$$(gofmt -l .)" || exit 1; test -z "$$out" || { echo "gofmt needed:"; echo "$$out"; exit 1; }
	@if command -v $(GITLEAKS) >/dev/null 2>&1; then \
		$(GITLEAKS) git --no-banner --redact . && $(GITLEAKS) git --staged --no-banner --redact .; \
	else \
		echo "SKIPPED: gitleaks is not installed, so secrets were not scanned (CI still scans)"; \
	fi

generate: ## rebuild generated files
	./duckface/build.sh

migrate: ## database migrations
	@echo "No database yet: migrate arrives with GS5."

seed: ## development data
	@echo "No database yet: seed arrives with GS5."

standards: ## refresh standards.md (pin with V=v0.1.0)
	./scripts/standards.sh $(V)
