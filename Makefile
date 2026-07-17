.PHONY: help run build tidy fmt vet test test-integration docker-up docker-down docker-logs migrate-up migrate-down

-include .env
export

MIGRATE_IMAGE ?= migrate/migrate:v4.17.1
# host.docker.internal resolves to the host from inside the migrate container on
# Docker Desktop, so it reaches a Postgres running on the host machine.
DB_URL ?= postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@host.docker.internal:$(POSTGRES_PORT)/$(POSTGRES_DB)?sslmode=$(POSTGRES_SSLMODE)

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

run: ## Run the service locally (requires a running Postgres)
	go run ./cmd/subscriptions

build: ## Build the binary into ./bin
	go build -o bin/subscriptions ./cmd/subscriptions

tidy: ## Sync go.mod / go.sum
	go mod tidy

fmt: ## Format the code
	go fmt ./...

vet: ## Run go vet
	go vet ./...

test: ## Run the unit tests
	go test ./... -count=1

test-integration: ## Run integration tests (needs Postgres; POSTGRES_* env or defaults)
	go test -tags=integration ./internal/repository/... -count=1

docker-up: ## Build and start the full stack (db + migrations + app)
	docker compose up --build -d

docker-down: ## Stop the stack and remove volumes
	docker compose down -v

docker-logs: ## Tail application logs
	docker compose logs -f app

migrate-up: ## Apply all migrations against DB_URL (dockerized migrate)
	docker run --rm -v $(PWD)/migrations:/migrations \
		$(MIGRATE_IMAGE) -path=/migrations -database "$(DB_URL)" up

migrate-down: ## Roll back the last migration
	docker run --rm -v $(PWD)/migrations:/migrations \
		$(MIGRATE_IMAGE) -path=/migrations -database "$(DB_URL)" down 1
