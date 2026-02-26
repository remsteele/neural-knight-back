FROM golang:1.24-alpine AS builder

WORKDIR /app
RUN apk add --no-cache git

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/neural-knight-api ./cmd/api

FROM alpine:3.20

RUN adduser -D -u 10001 appuser && apk add --no-cache ca-certificates tzdata
USER appuser
WORKDIR /app

COPY --from=builder /bin/neural-knight-api /app/neural-knight-api

EXPOSE 8080
ENTRYPOINT ["/app/neural-knight-api"]
