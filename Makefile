# Developer entry points. Run from the repo root; `make` lists targets.
# Multi-step logic lives in scripts/ so CI runs exactly the same commands.

.DEFAULT_GOAL := help
.PHONY: help up down migrate migrate-down migrate-status sqlc sqlc-check lint test test-short run-api devtoken check-brand api-client

help: ## List targets
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-16s %s\n", $$1, $$2}'

up: ## Start local Postgres (creates roles and the app database on first run)
	docker compose up -d --wait postgres

down: ## Stop local services
	docker compose down

migrate: ## Apply migrations as app_migrate
	@./scripts/migrate.sh up

migrate-down: ## Roll back the last migration
	@./scripts/migrate.sh down

migrate-status: ## Show migration status
	@./scripts/migrate.sh status

sqlc: ## Regenerate sqlc code
	go tool sqlc generate

sqlc-check: ## Fail if generated sqlc code is stale
	go tool sqlc diff

api-client: ## Regenerate frontend API clients from api/openapi.yaml
	@./scripts/gen-api-client.sh

lint: ## gofmt, go vet, golangci-lint, sqlc drift (same as CI)
	@./scripts/lint.sh

test: ## All tests incl. DB + cross-tenant leak suite (needs Docker or APP_TEST_DATABASE_URL)
	@./scripts/test.sh

test-short: ## Unit tests only (no database)
	@./scripts/test.sh --short

run-api: ## Run the API with settings from .env
	@./scripts/run-api.sh

# AS is also make's built-in assembler variable (default "as"): only honor a user-supplied value.
devtoken: ## Mint a dev bearer token: make devtoken AS=alice
	@./scripts/devtoken.sh "$(if $(filter command line environment,$(origin AS)),$(AS))"

check-brand: ## Fail if a brand name leaks outside config/brands (BRAND_DENYLIST=...)
	@./scripts/check-brand.sh
