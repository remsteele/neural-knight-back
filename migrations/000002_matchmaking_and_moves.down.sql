DROP INDEX IF EXISTS idx_matchmaking_queue_time_control_created_at;
DROP INDEX IF EXISTS idx_game_moves_game_id_ply;
DROP TABLE IF EXISTS matchmaking_queue_entries;
DROP TABLE IF EXISTS game_moves;
ALTER TABLE games DROP COLUMN IF EXISTS is_rated;
