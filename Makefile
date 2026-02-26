APP_NAME=neural-knight-api

.PHONY: tidy fmt test run sqlc swagger build docker-up docker-down

tidy:
	go mod tidy

fmt:
	gofmt -w ./cmd ./internal ./docs

test:
	go test ./...

run:
	go run ./cmd/api

sqlc:
	sqlc generate

swagger:
	swag init -g cmd/api/main.go -o docs --parseInternal

build:
	go build -o bin/$(APP_NAME) ./cmd/api

docker-up:
	docker compose up -d --build

docker-down:
	docker compose down
