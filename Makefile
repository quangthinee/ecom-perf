.PHONY: up down infra build test seed logs proto admin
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
proto:
	protoc --go_out=. --go_opt=module=github.com/quangthine/ecom-perf \
	       --go-grpc_out=. --go-grpc_opt=module=github.com/quangthine/ecom-perf \
	       proto/catalog.proto
admin:
	cd admin-web && npm run dev
