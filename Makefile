help:
	@echo "up down build logs fmt lint test test-unit test-race coverage check"
up:
	docker compose up --build -d
down:
	docker compose down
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
	go test -coverprofile=.coverage ./internal/...
	go tool cover -func=.coverage
check: build test lint
	go vet ./...
	docker compose config -q
