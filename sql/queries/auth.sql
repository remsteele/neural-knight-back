-- name: CreateRefreshToken :one
INSERT INTO auth_refresh_tokens (
    token_id,
    user_id,
    token_hash,
    expires_at
) VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetRefreshTokenByID :one
SELECT *
FROM auth_refresh_tokens
WHERE token_id = $1
LIMIT 1;

-- name: RevokeRefreshTokenByID :exec
UPDATE auth_refresh_tokens
SET revoked = TRUE,
    updated_at = NOW()
WHERE token_id = $1;

-- name: RevokeAllRefreshTokensForUser :exec
UPDATE auth_refresh_tokens
SET revoked = TRUE,
    updated_at = NOW()
WHERE user_id = $1 AND revoked = FALSE;

-- name: DeleteExpiredRefreshTokens :exec
DELETE FROM auth_refresh_tokens
WHERE expires_at < NOW() OR revoked = TRUE;
