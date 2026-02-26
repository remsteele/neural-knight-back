-- name: CreateUserProfile :one
INSERT INTO user_profiles (
    user_id,
    display_name,
    bio,
    country_code,
    avatar_url
) VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetUserProfile :one
SELECT *
FROM user_profiles
WHERE user_id = $1
LIMIT 1;

-- name: UpdateUserProfile :one
UPDATE user_profiles
SET display_name = $2,
    bio = $3,
    country_code = $4,
    avatar_url = $5,
    updated_at = NOW()
WHERE user_id = $1
RETURNING *;
