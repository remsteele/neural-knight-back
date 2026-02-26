-- name: CreateUser :one
INSERT INTO users (
    username,
    email,
    password_hash
) VALUES ($1, $2, $3)
RETURNING *;

-- name: GetUserByID :one
SELECT *
FROM users
WHERE id = $1
LIMIT 1;

-- name: GetUserByEmail :one
SELECT *
FROM users
WHERE email = $1
LIMIT 1;

-- name: GetUserByUsername :one
SELECT *
FROM users
WHERE username = $1
LIMIT 1;

-- name: UpdateUserLastLogin :exec
UPDATE users
SET last_login_at = NOW(),
    updated_at = NOW()
WHERE id = $1;

-- name: ListLeaderboard :many
SELECT
    u.id,
    u.username,
    p.display_name,
    p.avatar_url,
    r.rating,
    r.games_played,
    r.wins,
    r.losses,
    r.draws
FROM users u
INNER JOIN user_ratings r ON r.user_id = u.id
INNER JOIN user_profiles p ON p.user_id = u.id
WHERE u.is_active = TRUE
ORDER BY r.rating DESC, r.games_played DESC, u.username ASC
LIMIT $1 OFFSET $2;
