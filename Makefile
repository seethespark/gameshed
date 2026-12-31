# Game Shed task runner. Every command is run from here, the top folder.
# The website is its own Go module in website/, and the multiplayer service another in multiplayer/.

GITLEAKS ?= gitleaks
# CI gives each group a machine, so put a new game's tests in the quickest.
GAME_TESTS_1 := test-heliumhigh
GAME_TESTS_2 := test-tacticalcommand test-duckface
GAME_TESTS_3 := test-shedgolf test-mothtoaflame test-together
GAME_TESTS := $(GAME_TESTS_1) $(GAME_TESTS_2) $(GAME_TESTS_3)

.PHONY: production preview multiplayer-server github-secrets multiplayer test-multiplayer test-go test-games-1 test-games-2 test-games-3 $(GAME_TESTS) test-heliumhigh-alone test-heliumhigh-together dev db db-down test test-db test-games test-e2e lint generate migrate seed standards

dev: ## run the server on http://localhost:8080
	go -C website run .

test: test-go test-multiplayer test-games ## everything but the browsers. `make -j4 test` is much faster

test-go: ## the website's Go tests, and that it builds as Vercel and GitHub will
	go -C website test ./...
	scripts/vercel-build.sh
	scripts/deploy_test.sh

test-multiplayer: ## the multiplayer service, its own Go module
	cd multiplayer && go test -race ./...
	multiplayer/deploy/update_test.sh
	multiplayer/deploy/daily_test.sh
	cd multiplayer && go test -run Allocates ./server # allocations can't be counted under the race detector

multiplayer: ## run the multiplayer service on localhost:8090, with a throwaway key in multiplayer/data
	cd multiplayer && go run ./cmd/multiplayer -dev

# Each game's own proof that it still plays as its SPEC.md says. They don't depend on each other, so -j runs them side by side.

test-games: $(GAME_TESTS) ## every game, and the library they share for playing together

test-games-1: $(GAME_TESTS_1)
test-games-2: $(GAME_TESTS_2)
test-games-3: $(GAME_TESTS_3)

test-heliumhigh: test-heliumhigh-alone test-heliumhigh-together

test-heliumhigh-alone:
	node website/games/heliumhigh/test/flybot.js --quick
	node website/games/heliumhigh/test/golden.js

test-heliumhigh-together:
	node website/games/heliumhigh/test/duelbot.js --quick
	node website/games/heliumhigh/test/netbot.js --quick

test-tacticalcommand:
	node website/games/tacticalcommand/test/run.js --quick
	node --test website/games/tacticalcommand/test/together.test.js

test-duckface:
	node website/games/duckface/test/golden.js
	node website/games/duckface/test/run.js
	node --test website/games/duckface/test/together.test.js

test-shedgolf:
	node website/games/shedgolf/test/golfbot.js --quick
	node website/games/shedgolf/test/golden.js
	node --test website/games/shedgolf/test/together.test.js

test-mothtoaflame:
	node website/games/mothtoaflame/test/solver.js --quick
	node website/games/mothtoaflame/test/golden.js
	node website/games/mothtoaflame/test/duet.js --quick
	node --test website/games/mothtoaflame/test/together.test.js

test-together:
	node --test website/internal/multiplayer/test/*.test.js
	node --test website/e2e/share.test.js

test-e2e: ## Playwright: from the shed into every game, desktop and phone. SHARE=3/8 runs a part of it
	test -d website/e2e/node_modules || npm --prefix website/e2e ci
	cd website/e2e && $(if $(SHARE),node share.js $(SHARE),npx playwright test)

lint: ## go vet, gofmt and gitleaks
	go -C website vet ./...
	cd multiplayer && go vet ./...
	scripts/check-links.py
	@out="$$(gofmt -l .)" || exit 1; test -z "$$out" || { echo "gofmt needed:"; echo "$$out"; exit 1; }
	@if command -v $(GITLEAKS) >/dev/null 2>&1; then \
		$(GITLEAKS) git --no-banner --redact . && $(GITLEAKS) git --staged --no-banner --redact .; \
	else \
		echo "SKIPPED: gitleaks is not installed, so secrets were not scanned (CI still scans)"; \
	fi

generate: ## rebuild generated files
	./website/games/duckface/build.sh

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
	DATABASE_URL="$(DB_ADMIN)" go -C website run ./cmd/gameshed-admin migrate

.env: | .env.example ## settings for this machine only, never committed
	@umask 077; sed "s|^ENCRYPTION_KEY=$$|ENCRYPTION_KEY=$$(openssl rand -base64 32)|" .env.example > $@
	@echo "Made .env for this machine."

multiplayer-server: ## set up or change the multiplayer server over SSH, from .env.multiplayer
	multiplayer/deploy/deploy.sh

github-secrets: ## let GitHub run preview, production and multiplayer-server on every merge, from this machine's .env files
	scripts/github-secrets.sh

production: ## set up or update the live database, from .env.production
preview: ## set up or update the preview database, from .env.preview
production preview:
	@test -f .env.$@ || { echo "Put the $@ database's DATABASE_URL in .env.$@ first."; exit 1; }
	@chmod 600 .env.$@
	@test -z "$$(tail -c1 .env.$@)" || echo >> .env.$@
	@sed -i.old -E "/^(APP_ENV|ENCRYPTION_KEY)=(\"\"|'')?[[:space:]]*$$/d" .env.$@ && rm -f .env.$@.old # an empty one would hide the one added below
	@grep -q '^APP_ENV=' .env.$@ || echo 'APP_ENV=$@' >> .env.$@
	@grep -q '^ENCRYPTION_KEY=.' .env.$@ || { echo "ENCRYPTION_KEY=$$(openssl rand -base64 32)" >> .env.$@; \
		echo "Made a key in .env.$@. Keep a copy somewhere safe: without it, stored settings can't be read."; }
	go -C website run ./cmd/gameshed-admin -$@ migrate

test-db: ## every Go test, against a real PostgreSQL 18 (needs make db)
	GAMESHED_TEST_DATABASE_URL="$${GAMESHED_TEST_DATABASE_URL:-$(DB_ADMIN)}" go -C website test -count=1 ./...

seed: ## development data
	@echo "there is nothing to seed until accounts arrive (GS6)."

standards: ## refresh standards.md (pin with V=v0.1.0)
	./scripts/standards.sh $(V)
