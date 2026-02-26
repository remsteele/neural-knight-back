-- name: CreateUserRating :one
INSERT INTO user_ratings (user_id)
VALUES ($1)
RETURNING *;

-- name: GetUserRating :one
SELECT *
FROM user_ratings
WHERE user_id = $1
LIMIT 1;

-- name: UpdateUserRating :one
UPDATE user_ratings
SET rating = $2,
    games_played = $3,
    wins = $4,
    losses = $5,
    draws = $6,
    updated_at = NOW()
WHERE user_id = $1
RETURNING *;
