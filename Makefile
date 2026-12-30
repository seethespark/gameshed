# Game Shed task runner.

GITLEAKS ?= gitleaks

.PHONY: dev db db-down test test-db test-games test-e2e lint generate migrate seed standards

dev: ## run the server on http://localhost:8080
	go run .

test: ## Go tests, then the game tests
	go test ./...
	$(MAKE) test-games

test-games: ## each game's own proof that it still plays as its SPEC.md says
	node mothtoaflame/test/solver.js --quick
	node shedgolf/test/golfbot.js --quick
	node duckface/test/run.js
	node heliumhigh/test/flybot.js --quick
	node tacticalcommand/test/run.js --quick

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

DB_NAME := gameshed-pg
DB_PORT := 5434
DB_ADMIN := postgres://postgres:gameshed@localhost:$(DB_PORT)/gameshed?sslmode=disable

db: .env ## start PostgreSQL 18 in Docker, set it up, and point .env at it
	@docker start $(DB_NAME) >/dev/null 2>&1 || docker run -d --name $(DB_NAME) -e POSTGRES_PASSWORD=gameshed -e POSTGRES_DB=gameshed \
		-p 127.0.0.1:$(DB_PORT):5432 -v gameshed-pg:/var/lib/postgresql postgres:18.1-alpine
	@until docker exec $(DB_NAME) pg_isready -h localhost -U postgres -d gameshed >/dev/null 2>&1; do sleep 0.5; done
	@$(MAKE) --no-print-directory migrate
	@docker exec $(DB_NAME) psql -q -U postgres -d gameshed -c "ALTER ROLE gameshed_app LOGIN PASSWORD 'gameshed'"

db-down: ## stop the database and keep its data
	docker stop $(DB_NAME)

migrate: .env ## apply new migrations to the local database
	DATABASE_URL="$(DB_ADMIN)" go run ./cmd/gameshed-admin migrate

.env: ## settings for this machine only, never committed
	@umask 077; printf 'APP_ENV=development\nDATABASE_URL=postgres://gameshed_app:gameshed@localhost:$(DB_PORT)/gameshed?sslmode=disable\nENCRYPTION_KEY=%s\n' "$$(openssl rand -base64 32)" > $@
	@echo "Made .env for this machine."

test-db: ## every Go test, against a real PostgreSQL 18 (needs make db)
	GAMESHED_TEST_DATABASE_URL="$${GAMESHED_TEST_DATABASE_URL:-$(DB_ADMIN)}" go test -count=1 ./...

seed: ## development data
	@echo "there is nothing to seed until accounts arrive (GS6)."

standards: ## refresh standards.md (pin with V=v0.1.0)
	./scripts/standards.sh $(V)
