.PHONY: run build test lint fmt docker-up docker-down migrate-up migrate-down ollama-pull clean

BINARY=bin/server
MODULE=github.com/personal-document-ai

## Run the server (loads .env automatically)
run:
	go run ./cmd/server

## Build the binary
build:
	CGO_ENABLED=0 go build -ldflags="-w -s" -o $(BINARY) ./cmd/server

## Run tests
test:
	go test -v -race -count=1 ./...

## Run tests with coverage
test-coverage:
	go test -v -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

## Lint
lint:
	go vet ./...

## Format
fmt:
	gofmt -w .

## Start Docker services (DB + Ollama)
docker-up:
	docker compose up -d db ollama
	@echo "Waiting for PostgreSQL to be ready..."
	@until docker compose exec db pg_isready -U docai -d personal_document_ai >/dev/null 2>&1; do sleep 1; done
	@echo "PostgreSQL is ready"

## Stop Docker services
docker-down:
	docker compose down

## Run full Docker stack (app + services)
docker-all-up:
	docker compose up -d

## Apply database migrations
migrate-up:
	go run ./cmd/server migrate up

## Rollback last migration
migrate-down:
	go run ./cmd/server migrate down

## Pull Ollama models
ollama-pull:
	docker compose exec ollama ollama pull qwen2.5:7b
	docker compose exec ollama ollama pull snowflake-arctic-embed:137m
	@echo "Models pulled successfully"

## List available Ollama models
ollama-list:
	docker compose exec ollama ollama list

## Clean build artifacts
clean:
	rm -rf bin/ coverage.out coverage.html

## Show help
help:
	@grep -E '^##' Makefile | sed 's/^## //'
