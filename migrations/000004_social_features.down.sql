DROP INDEX IF EXISTS idx_notifications_user_unread_created_at;
DROP INDEX IF EXISTS idx_notifications_user_created_at;
DROP INDEX IF EXISTS idx_user_presence_last_seen;
DROP INDEX IF EXISTS idx_game_challenges_challenger_status;
DROP INDEX IF EXISTS idx_game_challenges_challengee_status_expiry;
DROP INDEX IF EXISTS idx_friendships_user_b;
DROP INDEX IF EXISTS idx_friendships_user_a;
DROP INDEX IF EXISTS idx_friend_requests_requester_status;
DROP INDEX IF EXISTS idx_friend_requests_receiver_status;
DROP INDEX IF EXISTS idx_friend_requests_pending_pair;

DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS game_challenges;
DROP TABLE IF EXISTS friendships;
DROP TABLE IF EXISTS friend_requests;
DROP TABLE IF EXISTS user_presence;
