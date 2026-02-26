# Neural Knight Backend (Go)

Modular backend API for a chess application using:
- `gin` for HTTP routing
- `postgres` for persistence
- `sqlc` for type-safe DB query code
- JWT auth with refresh-token rotation
- `swaggo/swag` for Swagger docs
- Docker and Docker Compose for local runtime

## Features

- User account system
- Login and register with JWT access + refresh tokens
- Session refresh and logout/logout-all
- User profile management
- Elo ratings and leaderboard
- Game creation and history (rated and unrated)
- Move submission with server-side legal move validation (UCI/SAN)
- Server-side chess clocks with per-turn time deduction + increment
- Canonical PGN/FEN tracking and validation using `github.com/notnil/chess`
- Realtime-friendly game endpoints:
  - `GET /api/v1/games/{id}/state`
  - `GET /api/v1/games/{id}/sync?since_ply=...&wait_ms=...` (long polling)
  - `POST /api/v1/games/{id}/resign`
- Matchmaking queue with rating preferences:
  - `no_rating` (casual, no Elo updates)
  - `similar_rating` (matches within rating gap threshold)
  - `doesnt_matter`
- Game finish flow that updates Elo for rated games only
- Player-only in-game chat

## Project structure

- `cmd/api`: application entrypoint
- `internal/config`: configuration loading
- `internal/database`: postgres connection setup
- `internal/db`: generated `sqlc` code
- `internal/repository`: transaction/store wrapper
- `internal/service`: business logic (auth, users, games, chat, queue, elo, move validation)
- `internal/api/handlers`: HTTP handlers
- `internal/api/routes`: API route registration
- `internal/middleware`: JWT auth middleware
- `sql/schema`: database schema for `sqlc`
- `sql/queries`: SQL query files for `sqlc`
- `migrations`: SQL migrations for DB bootstrap
- `docs`: swagger docs package

## Local development

1. Start postgres + api:

```bash
docker compose up -d --build
```

2. API base URL:

```text
http://localhost:8080
```

3. Swagger UI:

```text
http://localhost:8080/swagger/index.html
```

## Running without Docker

1. Start Postgres (or use docker compose postgres service).
2. Copy `.env.example` to `.env` and adjust values.
   Set `CORS_ALLOWED_ORIGINS` to your frontend origin(s), comma-separated.
3. Run:

```bash
make tidy
make sqlc
make run
```

## Useful commands

```bash
make fmt
make test
make sqlc
make swagger
make build
```

## Notes

- Initial schema is mounted into postgres via `docker-entrypoint-initdb.d` for fresh volumes.
- On API startup, the app runs idempotent schema reconciliation for migrations `000002_matchmaking_and_moves` and `000003_game_clocks` to patch existing volumes.
- If you need to regenerate DB code, update files in `sql/queries` then run `make sqlc`.
- If you update route annotations, regenerate swagger docs with `make swagger`.
- Browser clients require CORS preflight; configure `CORS_ALLOWED_ORIGINS` for your frontend hosts.
