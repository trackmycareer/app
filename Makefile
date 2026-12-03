.PHONY: dev-db build test lint clean up down seed-testuser

# Creates one verified test user with a large career history on the running
# local API. Pass options with ARGS, e.g. make seed-testuser ARGS="-scale huge".
seed-testuser:
	cd backend && go run ./cmd/seed-testuser $(ARGS)

dev-db:
	docker compose -f docker-compose.dev.yml up -d

build:
	cd backend && go build -trimpath -o bin/server ./cmd/server
	cd frontend && npm run build

test:
	cd backend && go test ./...
	cd frontend && npm run lint

lint:
	cd backend && golangci-lint run ./...
	cd frontend && npm run lint && npm run format:check

clean:
	cd backend && rm -rf bin/
	cd frontend && rm -rf dist/ node_modules/

up:
	docker compose up --build -d

down:
	docker compose down
