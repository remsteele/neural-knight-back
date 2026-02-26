-- name: CreateGameChatMessage :one
INSERT INTO game_chats (
    game_id,
    user_id,
    message
) VALUES ($1, $2, $3)
RETURNING *;

-- name: ListGameChatMessages :many
SELECT gc.id,
       gc.game_id,
       gc.user_id,
       gc.message,
       gc.created_at,
       u.username,
       p.display_name,
       p.avatar_url
FROM game_chats gc
INNER JOIN users u ON u.id = gc.user_id
INNER JOIN user_profiles p ON p.user_id = gc.user_id
WHERE gc.game_id = $1
ORDER BY gc.created_at DESC
LIMIT $2 OFFSET $3;
