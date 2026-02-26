-- name: CreateGame :one
INSERT INTO games (
    white_user_id,
    black_user_id,
    status,
    time_control,
    opening_name,
    initial_fen,
    final_fen,
    is_rated,
    white_elo_before,
    black_elo_before,
    white_elo_after,
    black_elo_after,
    white_time_left_ms,
    black_time_left_ms,
    increment_ms,
    turn_started_at
) VALUES (
    $1,
    $2,
    'in_progress',
    $3,
    $4,
    $5,
    $5,
    $6,
    $7,
    $8,
    $7,
    $8,
    $9,
    $10,
    $11,
    NOW()
)
RETURNING *;

-- name: GetGameByID :one
SELECT *
FROM games
WHERE id = $1
LIMIT 1;

-- name: GetGameByIDForUpdate :one
SELECT *
FROM games
WHERE id = $1
LIMIT 1
FOR UPDATE;

-- name: ListGamesForUser :many
SELECT *
FROM games
WHERE white_user_id = $1 OR black_user_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: ListActiveGamesForUser :many
SELECT *
FROM games
WHERE (white_user_id = $1 OR black_user_id = $1)
  AND status IN ('pending', 'in_progress')
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: UpdateGamePosition :one
UPDATE games
SET final_fen = $2,
    pgn = $3
WHERE id = $1
RETURNING *;

-- name: UpdateGamePositionAndClock :one
UPDATE games
SET final_fen = $2,
    pgn = $3,
    white_time_left_ms = $4,
    black_time_left_ms = $5,
    turn_started_at = $6
WHERE id = $1
RETURNING *;

-- name: FinishGame :one
UPDATE games
SET status = 'finished',
    result = $2,
    final_fen = $3,
    pgn = $4,
    ended_at = NOW(),
    white_elo_after = $5,
    black_elo_after = $6,
    white_elo_delta = $7,
    black_elo_delta = $8,
    white_time_left_ms = $9,
    black_time_left_ms = $10
WHERE id = $1
RETURNING *;

-- name: AbortGame :one
UPDATE games
SET status = 'aborted',
    result = 'unknown',
    ended_at = NOW()
WHERE id = $1
RETURNING *;

-- name: IsGameParticipant :one
SELECT EXISTS (
    SELECT 1
    FROM games
    WHERE id = $1
      AND (white_user_id = $2 OR black_user_id = $2)
);

-- name: GetGameHistoryByResult :many
SELECT *
FROM games
WHERE (white_user_id = $1 OR black_user_id = $1)
  AND status = 'finished'
  AND result = $2
ORDER BY ended_at DESC
LIMIT $3 OFFSET $4;
