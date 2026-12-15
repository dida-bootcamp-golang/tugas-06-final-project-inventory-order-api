# Development commands. Values come from .env (copy .env.example first).
-include .env
export

TEST_DSN := postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@127.0.0.1:$(POSTGRES_PORT)/$(POSTGRES_DB)_test?sslmode=disable
ZIP_NAME := final-project-inventory-order-api.zip

.PHONY: help infra-up infra-down infra-logs migrate-up migrate-down migrate-status seed run \
        fmt vet test test-integration check build zip

help:
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-18s %s\n", $$1, $$2}'

infra-up: ## start project Postgres and Redis (fp-inventory-*)
	docker compose up -d --wait

infra-down: ## stop project containers (volumes are kept)
	docker compose down

infra-logs: ## follow container logs
	docker compose logs -f

migrate-up: ## apply all migrations
	go run . migrate up

migrate-down: ## roll back the latest migration
	go run . migrate down

migrate-status: ## show migration status
	go run . migrate status

seed: ## insert development data (idempotent)
	go run . seed

run: ## start the API
	go run .

fmt: ## format code
	gofmt -w .

vet:
	go vet ./...
	go vet -tags integration ./...

test: ## unit tests
	go test -race -count=1 ./...

test-integration: ## unit + integration tests against the *_test database
	@echo "go test -tags integration -race -count=1 -p 1 ./... (test credentials not echoed)"
	@APP_TEST_POSTGRES_DSN='$(TEST_DSN)' \
	APP_TEST_REDIS_ADDR=127.0.0.1:$(REDIS_PORT) APP_TEST_REDIS_PASSWORD='$(REDIS_PASSWORD)' APP_TEST_REDIS_DB=15 \
	go test -tags integration -race -count=1 -p 1 ./...

check: vet test-integration ## everything CI runs
	@test -z "$$(gofmt -l .)" || (gofmt -l . && echo "run make fmt" && exit 1)

build:
	go build -o bin/inventory-order-api .

zip: ## submission archive from the committed tree (no .env, no config.json, no .git)
	git archive --format=zip -o $(ZIP_NAME) HEAD
	@echo "created $(ZIP_NAME)"
