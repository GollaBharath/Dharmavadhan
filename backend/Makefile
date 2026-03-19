.PHONY: dev build test migrate embed-dev qdrant-up infra-up infra-down lint

## dev: Start Go backend in dev mode (requires infra-up first)
dev:
	APP_ENV=development go run cmd/main.go

## build: Compile the Go binary
build:
	go build -o bin/dharmaai ./cmd/main.go

## test: Run Go tests
test:
	go test ./... -v

## migrate: Run DB migrations only
migrate:
	go run -v ./cmd/migrate/main.go

## lint: Run linter
lint:
	golangci-lint run ./...

## embed-dev: Start the IndicBERT embedding service (Python venv)
embed-dev:
	HF_TOKEN=$$HF_TOKEN /home/dead/dharmaai-venv/bin/uvicorn main:app \
		--host 0.0.0.0 --port 8001 \
		--app-dir $(shell pwd)/../embedding-service

## qdrant-up: Start Qdrant only
qdrant-up:
	docker compose -f ../infra/docker-compose.yml up -d qdrant

## infra-up: Start all infra (postgres, redis, qdrant, traefik)
infra-up:
	docker compose -f ../infra/docker-compose.yml up -d

## infra-down: Stop all infra
infra-down:
	docker compose -f ../infra/docker-compose.yml down

## help: Print this help
help:
	@grep -E '^## ' Makefile | sed 's/^## //'
