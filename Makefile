help:
	@echo "up down monitoring build logs fmt lint test test-unit test-race coverage check generate generate-api generate-sql migrate-up migrate-down seed test-integration test-e2e load-smoke load-test load-stress load-spike load-soak load-concurrent load-idempotency load-mixed"
up:
	docker compose up --build -d
down:
	docker compose --profile monitoring down
build:
	go build ./...
logs:
	docker compose logs -f
fmt:
	go fmt ./...
lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run
test test-unit:
	go test ./...
test-race:
	go test -race ./...
coverage:
	go test -count=1 -tags=integration -coverpkg=./internal/order,./internal/kitchen,./internal/outbox,./internal/webhook -coverprofile=.coverage ./internal/order ./internal/kitchen ./internal/outbox ./internal/webhook ./tests/integration
	go tool cover -func=.coverage
check: build test lint
	go vet ./...
	docker compose config -q
generate: generate-sql generate-api
generate-api:
	go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0 -config api/contract.yml api/openapi.yaml
	go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0 -config api/staff.yml api/restaurant.yaml
generate-sql:
	docker run --rm -v "$(CURDIR):/src" -w /src sqlc/sqlc:1.30.0 generate
migrate-up:
	docker compose run --rm migrate up
	docker compose run --rm migrate-restaurant up
migrate-down:
	docker compose run --rm migrate down 1
	docker compose run --rm migrate-restaurant down 1
seed:
	docker compose run --rm seed
test-integration:
	go test -count=1 -tags=integration ./tests/integration
monitoring:
	docker compose --profile monitoring up -d --build
test-e2e:
	sh tests/e2e/run.sh
PYTHON ?= python3
load-test:
	$(PYTHON) tests/load/run.py load
load-smoke load-stress load-spike load-soak load-concurrent load-idempotency load-mixed:
	$(PYTHON) tests/load/run.py $(patsubst load-%,%,$@)
