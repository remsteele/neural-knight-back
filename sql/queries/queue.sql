-- name: UpsertQueueEntry :one
INSERT INTO matchmaking_queue_entries (
    user_id,
    rating_preference,
    time_control
) VALUES ($1, $2, $3)
ON CONFLICT (user_id)
DO UPDATE SET rating_preference = EXCLUDED.rating_preference,
              time_control = EXCLUDED.time_control,
              updated_at = NOW()
RETURNING *;

-- name: GetQueueEntryByUser :one
SELECT *
FROM matchmaking_queue_entries
WHERE user_id = $1
LIMIT 1;

-- name: GetQueueEntryByUserForUpdate :one
SELECT *
FROM matchmaking_queue_entries
WHERE user_id = $1
LIMIT 1
FOR UPDATE;

-- name: DeleteQueueEntryByUser :exec
DELETE FROM matchmaking_queue_entries
WHERE user_id = $1;

-- name: DeleteQueueEntryByID :exec
DELETE FROM matchmaking_queue_entries
WHERE id = $1;

-- name: ListQueueCandidatesByTimeControlForUpdate :many
SELECT q.id,
       q.user_id,
       q.rating_preference,
       q.time_control,
       q.created_at,
       q.updated_at,
       r.rating
FROM matchmaking_queue_entries q
INNER JOIN user_ratings r ON r.user_id = q.user_id
WHERE q.time_control = $1
  AND q.user_id <> $2
ORDER BY q.created_at ASC
FOR UPDATE;
