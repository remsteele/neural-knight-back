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
	@if command -v swag >/dev/null 2>&1; then \
		swag init -g cmd/api/main.go -o docs --parseInternal; \
	elif [ -d "$$(go env GOPATH)/pkg/mod/github.com/swaggo/swag@v1.16.6/cmd/swag" ]; then \
		cd "$$(go env GOPATH)/pkg/mod/github.com/swaggo/swag@v1.16.6/cmd/swag" && go run . init -g cmd/api/main.go -d $(CURDIR) -o $(CURDIR)/docs --parseInternal; \
	else \
		go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g cmd/api/main.go -o docs --parseInternal; \
	fi

build:
	go build -o bin/$(APP_NAME) ./cmd/api

docker-up:
	docker compose up -d --build

docker-down:
	docker compose down
