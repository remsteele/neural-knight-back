-- name: UpsertUserPresence :one
INSERT INTO user_presence (
    user_id,
    last_seen_at,
    updated_at
) VALUES ($1, NOW(), NOW())
ON CONFLICT (user_id)
DO UPDATE SET last_seen_at = NOW(),
              updated_at = NOW()
RETURNING *;

-- name: GetSocialUserByID :one
SELECT u.id AS user_id,
       u.username,
       p.display_name,
       p.avatar_url,
       r.rating,
       COALESCE(up.last_seen_at, TO_TIMESTAMP(0)) AS last_seen_at,
       (COALESCE(up.last_seen_at, TO_TIMESTAMP(0)) >= NOW() - INTERVAL '2 minutes') AS is_online
FROM users u
INNER JOIN user_profiles p ON p.user_id = u.id
INNER JOIN user_ratings r ON r.user_id = u.id
LEFT JOIN user_presence up ON up.user_id = u.id
WHERE u.id = $1
LIMIT 1;

-- name: CreateFriendRequest :one
INSERT INTO friend_requests (
    requester_id,
    receiver_id,
    status
) VALUES ($1, $2, 'pending')
RETURNING *;

-- name: GetPendingFriendRequestBetweenUsers :one
SELECT *
FROM friend_requests
WHERE status = 'pending'
  AND (
    (requester_id = $1 AND receiver_id = $2)
    OR
    (requester_id = $2 AND receiver_id = $1)
  )
LIMIT 1;

-- name: GetFriendRequestByIDForUpdate :one
SELECT *
FROM friend_requests
WHERE id = $1
LIMIT 1
FOR UPDATE;

-- name: UpdateFriendRequestStatus :one
UPDATE friend_requests
SET status = $2,
    updated_at = NOW(),
    responded_at = NOW()
WHERE id = $1
RETURNING *;

-- name: ListIncomingFriendRequests :many
SELECT fr.id,
       fr.requester_id,
       fr.receiver_id,
       fr.status,
       fr.created_at,
       fr.updated_at,
       fr.responded_at,
       u.username,
       p.display_name,
       p.avatar_url,
       r.rating,
       COALESCE(up.last_seen_at, TO_TIMESTAMP(0)) AS last_seen_at,
       (COALESCE(up.last_seen_at, TO_TIMESTAMP(0)) >= NOW() - INTERVAL '2 minutes') AS is_online
FROM friend_requests fr
INNER JOIN users u ON u.id = fr.requester_id
INNER JOIN user_profiles p ON p.user_id = fr.requester_id
INNER JOIN user_ratings r ON r.user_id = fr.requester_id
LEFT JOIN user_presence up ON up.user_id = fr.requester_id
WHERE fr.receiver_id = $1
  AND fr.status = 'pending'
ORDER BY fr.created_at DESC
LIMIT $2 OFFSET $3;

-- name: ListOutgoingFriendRequests :many
SELECT fr.id,
       fr.requester_id,
       fr.receiver_id,
       fr.status,
       fr.created_at,
       fr.updated_at,
       fr.responded_at,
       u.username,
       p.display_name,
       p.avatar_url,
       r.rating,
       COALESCE(up.last_seen_at, TO_TIMESTAMP(0)) AS last_seen_at,
       (COALESCE(up.last_seen_at, TO_TIMESTAMP(0)) >= NOW() - INTERVAL '2 minutes') AS is_online
FROM friend_requests fr
INNER JOIN users u ON u.id = fr.receiver_id
INNER JOIN user_profiles p ON p.user_id = fr.receiver_id
INNER JOIN user_ratings r ON r.user_id = fr.receiver_id
LEFT JOIN user_presence up ON up.user_id = fr.receiver_id
WHERE fr.requester_id = $1
  AND fr.status = 'pending'
ORDER BY fr.created_at DESC
LIMIT $2 OFFSET $3;

-- name: CreateFriendship :one
INSERT INTO friendships (
    user_a_id,
    user_b_id
) VALUES ($1, $2)
ON CONFLICT (user_a_id, user_b_id)
DO UPDATE SET user_a_id = friendships.user_a_id
RETURNING *;

-- name: GetFriendshipByUsers :one
SELECT *
FROM friendships
WHERE user_a_id = $1
  AND user_b_id = $2
LIMIT 1;

-- name: DeleteFriendshipByUsers :exec
DELETE FROM friendships
WHERE user_a_id = $1
  AND user_b_id = $2;

-- name: ListFriendsForUser :many
SELECT f.id AS friendship_id,
       f.user_b_id AS friend_user_id,
       u.username,
       p.display_name,
       p.avatar_url,
       r.rating,
       COALESCE(up.last_seen_at, TO_TIMESTAMP(0)) AS last_seen_at,
       (COALESCE(up.last_seen_at, TO_TIMESTAMP(0)) >= NOW() - INTERVAL '2 minutes') AS is_online,
       f.created_at
FROM friendships f
INNER JOIN users u ON u.id = f.user_b_id
INNER JOIN user_profiles p ON p.user_id = u.id
INNER JOIN user_ratings r ON r.user_id = u.id
LEFT JOIN user_presence up ON up.user_id = u.id
WHERE f.user_a_id = $1
UNION ALL
SELECT f.id AS friendship_id,
       f.user_a_id AS friend_user_id,
       u.username,
       p.display_name,
       p.avatar_url,
       r.rating,
       COALESCE(up.last_seen_at, TO_TIMESTAMP(0)) AS last_seen_at,
       (COALESCE(up.last_seen_at, TO_TIMESTAMP(0)) >= NOW() - INTERVAL '2 minutes') AS is_online,
       f.created_at
FROM friendships f
INNER JOIN users u ON u.id = f.user_a_id
INNER JOIN user_profiles p ON p.user_id = u.id
INNER JOIN user_ratings r ON r.user_id = u.id
LEFT JOIN user_presence up ON up.user_id = u.id
WHERE f.user_b_id = $1
ORDER BY is_online DESC, last_seen_at DESC, username ASC;

-- name: CreateGameChallenge :one
INSERT INTO game_challenges (
    challenger_id,
    challengee_id,
    status,
    time_control,
    opening_name,
    initial_fen,
    is_rated,
    source_game_id,
    expires_at
) VALUES ($1, $2, 'pending', $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: GetGameChallengeByID :one
SELECT *
FROM game_challenges
WHERE id = $1
LIMIT 1;

-- name: GetGameChallengeByIDForUpdate :one
SELECT *
FROM game_challenges
WHERE id = $1
LIMIT 1
FOR UPDATE;

-- name: GetPendingOutgoingChallenge :one
SELECT *
FROM game_challenges
WHERE challenger_id = $1
  AND challengee_id = $2
  AND status = 'pending'
  AND expires_at > NOW()
ORDER BY created_at DESC
LIMIT 1;

-- name: ExpirePendingGameChallenges :exec
UPDATE game_challenges
SET status = 'expired',
    updated_at = NOW()
WHERE status = 'pending'
  AND expires_at <= NOW();

-- name: UpdateGameChallengeStatus :one
UPDATE game_challenges
SET status = $2,
    updated_at = NOW(),
    responded_at = NOW()
WHERE id = $1
RETURNING *;

-- name: ListIncomingGameChallenges :many
SELECT gc.id,
       gc.challenger_id,
       gc.challengee_id,
       gc.status,
       gc.time_control,
       gc.opening_name,
       gc.initial_fen,
       gc.is_rated,
       gc.source_game_id,
       gc.created_at,
       gc.updated_at,
       gc.responded_at,
       gc.expires_at,
       u.username,
       p.display_name,
       p.avatar_url,
       r.rating,
       COALESCE(up.last_seen_at, TO_TIMESTAMP(0)) AS last_seen_at,
       (COALESCE(up.last_seen_at, TO_TIMESTAMP(0)) >= NOW() - INTERVAL '2 minutes') AS is_online
FROM game_challenges gc
INNER JOIN users u ON u.id = gc.challenger_id
INNER JOIN user_profiles p ON p.user_id = gc.challenger_id
INNER JOIN user_ratings r ON r.user_id = gc.challenger_id
LEFT JOIN user_presence up ON up.user_id = gc.challenger_id
WHERE gc.challengee_id = $1
  AND gc.status = 'pending'
  AND gc.expires_at > NOW()
ORDER BY gc.created_at DESC
LIMIT $2 OFFSET $3;

-- name: ListOutgoingGameChallenges :many
SELECT gc.id,
       gc.challenger_id,
       gc.challengee_id,
       gc.status,
       gc.time_control,
       gc.opening_name,
       gc.initial_fen,
       gc.is_rated,
       gc.source_game_id,
       gc.created_at,
       gc.updated_at,
       gc.responded_at,
       gc.expires_at,
       u.username,
       p.display_name,
       p.avatar_url,
       r.rating,
       COALESCE(up.last_seen_at, TO_TIMESTAMP(0)) AS last_seen_at,
       (COALESCE(up.last_seen_at, TO_TIMESTAMP(0)) >= NOW() - INTERVAL '2 minutes') AS is_online
FROM game_challenges gc
INNER JOIN users u ON u.id = gc.challengee_id
INNER JOIN user_profiles p ON p.user_id = gc.challengee_id
INNER JOIN user_ratings r ON r.user_id = gc.challengee_id
LEFT JOIN user_presence up ON up.user_id = gc.challengee_id
WHERE gc.challenger_id = $1
  AND gc.status = 'pending'
  AND gc.expires_at > NOW()
ORDER BY gc.created_at DESC
LIMIT $2 OFFSET $3;

-- name: CreateNotification :one
INSERT INTO notifications (
    user_id,
    actor_user_id,
    kind,
    title,
    message,
    friend_request_id,
    challenge_id,
    game_id
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: ListNotificationsForUser :many
SELECT n.id,
       n.user_id,
       n.actor_user_id,
       n.kind,
       n.title,
       n.message,
       n.friend_request_id,
       n.challenge_id,
       n.game_id,
       n.is_read,
       n.created_at,
       n.read_at,
       u.username AS actor_username,
       p.display_name AS actor_display_name,
       p.avatar_url AS actor_avatar_url
FROM notifications n
LEFT JOIN users u ON u.id = n.actor_user_id
LEFT JOIN user_profiles p ON p.user_id = n.actor_user_id
WHERE n.user_id = $1
ORDER BY n.created_at DESC
LIMIT $2 OFFSET $3;

-- name: CountUnreadNotifications :one
SELECT COUNT(*)
FROM notifications
WHERE user_id = $1
  AND is_read = FALSE;

-- name: MarkNotificationRead :one
UPDATE notifications
SET is_read = TRUE,
    read_at = NOW()
WHERE id = $1
  AND user_id = $2
RETURNING *;

-- name: MarkAllNotificationsRead :exec
UPDATE notifications
SET is_read = TRUE,
    read_at = NOW()
WHERE user_id = $1
  AND is_read = FALSE;
