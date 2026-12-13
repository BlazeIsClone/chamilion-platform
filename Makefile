# Developer entry points. Run from the repo root.
SHELL := /bin/bash
-include .env
export

MIGRATE_URL ?= $(APP_MIGRATE_DATABASE_URL)

.PHONY: help up down migrate migrate-down migrate-status sqlc sqlc-check test test-short lint run-api devtoken check-brand

help: ## List targets
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-16s %s\n", $$1, $$2}'

up: ## Start local Postgres (creates roles and the app database on first run)
	docker compose up -d --wait postgres

down: ## Stop local services
	docker compose down

migrate: ## Apply migrations as app_migrate
	go tool goose -dir migrations postgres "$(MIGRATE_URL)" up

migrate-down: ## Roll back the last migration
	go tool goose -dir migrations postgres "$(MIGRATE_URL)" down

migrate-status: ## Show migration status
	go tool goose -dir migrations postgres "$(MIGRATE_URL)" status

sqlc: ## Regenerate sqlc code
	go tool sqlc generate

sqlc-check: ## Fail if generated sqlc code is stale
	go tool sqlc diff

test: ## All tests incl. DB + cross-tenant leak suite (needs Docker or APP_TEST_DATABASE_URL)
	go test -race -count=1 ./...

test-short: ## Unit tests only (no database)
	go test -short ./...

lint: ## go vet + gofmt check
	go vet ./... && test -z "$$(gofmt -l .)"

run-api: ## Run the API with settings from .env
	go run ./cmd/api

devtoken: ## Mint a dev bearer token: make devtoken AS=alice
	@go run ./cmd/devtoken -user "$(AS)"

check-brand: ## Fail if a brand name leaks outside config/brands (BRAND_DENYLIST=...)
	./scripts/check-brand.sh
