ALTER TABLE games
    ADD COLUMN IF NOT EXISTS is_rated BOOLEAN NOT NULL DEFAULT TRUE;

CREATE TABLE IF NOT EXISTS game_moves (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    game_id UUID NOT NULL REFERENCES games(id) ON DELETE CASCADE,
    ply INTEGER NOT NULL,
    player_user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    move_uci VARCHAR(10) NOT NULL,
    move_san VARCHAR(20) NOT NULL,
    fen_after TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (game_id, ply)
);

CREATE TABLE IF NOT EXISTS matchmaking_queue_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    rating_preference TEXT NOT NULL CHECK (rating_preference IN ('no_rating', 'similar_rating', 'doesnt_matter')),
    time_control VARCHAR(30) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_game_moves_game_id_ply ON game_moves (game_id, ply ASC);
CREATE INDEX IF NOT EXISTS idx_matchmaking_queue_time_control_created_at ON matchmaking_queue_entries (time_control, created_at ASC);
