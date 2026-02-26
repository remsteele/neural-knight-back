-- name: CreateGameMove :one
INSERT INTO game_moves (
    game_id,
    ply,
    player_user_id,
    move_uci,
    move_san,
    fen_after
) VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListGameMoves :many
SELECT *
FROM game_moves
WHERE game_id = $1
ORDER BY ply ASC;

-- name: ListGameMovesAfterPly :many
SELECT *
FROM game_moves
WHERE game_id = $1
  AND ply > $2
ORDER BY ply ASC;

-- name: GetLastGameMove :one
SELECT *
FROM game_moves
WHERE game_id = $1
ORDER BY ply DESC
LIMIT 1;
