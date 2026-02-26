ALTER TABLE games
    DROP COLUMN IF EXISTS turn_started_at,
    DROP COLUMN IF EXISTS increment_ms,
    DROP COLUMN IF EXISTS black_time_left_ms,
    DROP COLUMN IF EXISTS white_time_left_ms;
