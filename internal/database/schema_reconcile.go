package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

var startupSchemaReconcileStatements = []string{
	`ALTER TABLE games
	    ADD COLUMN IF NOT EXISTS is_rated BOOLEAN NOT NULL DEFAULT TRUE`,
	`ALTER TABLE games
	    ADD COLUMN IF NOT EXISTS white_time_left_ms BIGINT NOT NULL DEFAULT 600000`,
	`ALTER TABLE games
	    ADD COLUMN IF NOT EXISTS black_time_left_ms BIGINT NOT NULL DEFAULT 600000`,
	`ALTER TABLE games
	    ADD COLUMN IF NOT EXISTS increment_ms INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE games
	    ADD COLUMN IF NOT EXISTS turn_started_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`,
	`CREATE TABLE IF NOT EXISTS game_moves (
	    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	    game_id UUID NOT NULL REFERENCES games(id) ON DELETE CASCADE,
	    ply INTEGER NOT NULL,
	    player_user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	    move_uci VARCHAR(10) NOT NULL,
	    move_san VARCHAR(20) NOT NULL,
	    fen_after TEXT NOT NULL,
	    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	    UNIQUE (game_id, ply)
	)`,
	`CREATE TABLE IF NOT EXISTS matchmaking_queue_entries (
	    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	    user_id UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
	    rating_preference TEXT NOT NULL CHECK (rating_preference IN ('no_rating', 'similar_rating', 'doesnt_matter')),
	    time_control VARCHAR(30) NOT NULL,
	    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,
	`CREATE INDEX IF NOT EXISTS idx_game_moves_game_id_ply ON game_moves (game_id, ply ASC)`,
	`CREATE INDEX IF NOT EXISTS idx_matchmaking_queue_time_control_created_at ON matchmaking_queue_entries (time_control, created_at ASC)`,
	`CREATE TABLE IF NOT EXISTS user_presence (
	    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
	    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
	)`,
	`CREATE TABLE IF NOT EXISTS friend_requests (
	    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	    requester_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	    receiver_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'declined', 'canceled')),
	    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	    responded_at TIMESTAMPTZ NOT NULL DEFAULT TO_TIMESTAMP(0),
	    CHECK (requester_id <> receiver_id)
	)`,
	`CREATE TABLE IF NOT EXISTS friendships (
	    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	    user_a_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	    user_b_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	    CHECK (user_a_id <> user_b_id),
	    CHECK (user_a_id < user_b_id),
	    UNIQUE (user_a_id, user_b_id)
	)`,
	`CREATE TABLE IF NOT EXISTS game_challenges (
	    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	    challenger_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	    challengee_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'declined', 'canceled', 'expired')),
	    time_control VARCHAR(30) NOT NULL DEFAULT 'blitz_5_0',
	    opening_name VARCHAR(120) NOT NULL DEFAULT '',
	    initial_fen TEXT NOT NULL DEFAULT 'startpos',
	    is_rated BOOLEAN NOT NULL DEFAULT TRUE,
	    source_game_id UUID REFERENCES games(id) ON DELETE SET NULL,
	    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	    responded_at TIMESTAMPTZ NOT NULL DEFAULT TO_TIMESTAMP(0),
	    expires_at TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '7 days'),
	    CHECK (challenger_id <> challengee_id)
	)`,
	`CREATE TABLE IF NOT EXISTS notifications (
	    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
	    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	    actor_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
	    kind TEXT NOT NULL CHECK (kind IN (
	        'friend_request',
	        'friend_request_accepted',
	        'friend_request_declined',
	        'challenge_received',
	        'challenge_accepted',
	        'challenge_declined',
	        'rematch_received',
	        'rematch_accepted'
	    )),
	    title VARCHAR(120) NOT NULL DEFAULT '',
	    message TEXT NOT NULL DEFAULT '',
	    friend_request_id UUID REFERENCES friend_requests(id) ON DELETE SET NULL,
	    challenge_id UUID REFERENCES game_challenges(id) ON DELETE SET NULL,
	    game_id UUID REFERENCES games(id) ON DELETE SET NULL,
	    is_read BOOLEAN NOT NULL DEFAULT FALSE,
	    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	    read_at TIMESTAMPTZ NOT NULL DEFAULT TO_TIMESTAMP(0)
	)`,
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_friend_requests_pending_pair
	    ON friend_requests (LEAST(requester_id, receiver_id), GREATEST(requester_id, receiver_id))
	    WHERE status = 'pending'`,
	`CREATE INDEX IF NOT EXISTS idx_friend_requests_receiver_status ON friend_requests(receiver_id, status, created_at DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_friend_requests_requester_status ON friend_requests(requester_id, status, created_at DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_friendships_user_a ON friendships(user_a_id)`,
	`CREATE INDEX IF NOT EXISTS idx_friendships_user_b ON friendships(user_b_id)`,
	`CREATE INDEX IF NOT EXISTS idx_game_challenges_challengee_status_expiry ON game_challenges(challengee_id, status, expires_at)`,
	`CREATE INDEX IF NOT EXISTS idx_game_challenges_challenger_status ON game_challenges(challenger_id, status, created_at DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_user_presence_last_seen ON user_presence(last_seen_at DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_notifications_user_created_at ON notifications(user_id, created_at DESC)`,
	`CREATE INDEX IF NOT EXISTS idx_notifications_user_unread_created_at ON notifications(user_id, is_read, created_at DESC)`,
}

func ReconcileSchema(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin schema reconciliation tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var hasBaseSchema bool
	if err := tx.QueryRow(ctx, `
SELECT to_regclass('public.users') IS NOT NULL
   AND to_regclass('public.games') IS NOT NULL
`).Scan(&hasBaseSchema); err != nil {
		return fmt.Errorf("detect base schema: %w", err)
	}

	if !hasBaseSchema {
		return fmt.Errorf("base schema missing: expected public.users and public.games")
	}

	for i, statement := range startupSchemaReconcileStatements {
		if _, err := tx.Exec(ctx, statement); err != nil {
			return fmt.Errorf("apply schema reconciliation step %d: %w", i+1, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit schema reconciliation tx: %w", err)
	}

	return nil
}
