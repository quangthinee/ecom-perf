.PHONY: up down infra build test seed logs
infra:
	docker compose up -d mongo redis
up:
	docker compose up -d --build
down:
	docker compose down -v
build:
	go build ./...
test:
	go test ./... -count=1 -p 1
seed:
	go run ./cmd/seed
logs:
	docker compose logs -f api
