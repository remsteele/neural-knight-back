package models

import (
	"time"

	"github.com/google/uuid"
)

type SuccessResponse struct {
	Data interface{} `json:"data"`
}

type ErrorResponse struct {
	Error APIError `json:"error"`
}

type RegisterRequest struct {
	Username string `json:"username" binding:"required,min=3,max=40"`
	Email    string `json:"email" binding:"required,email,max=255"`
	Password string `json:"password" binding:"required,min=8,max=72"`
}

type LoginRequest struct {
	Identifier string `json:"identifier" binding:"required,max=255"`
	Password   string `json:"password" binding:"required,min=8,max=72"`
}

type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type LogoutRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type AuthResponse struct {
	User   UserAccount       `json:"user"`
	Tokens TokenPairResponse `json:"tokens"`
}

type TokenPairResponse struct {
	TokenType        string `json:"token_type"`
	AccessToken      string `json:"access_token"`
	RefreshToken     string `json:"refresh_token"`
	AccessExpiresIn  int64  `json:"access_expires_in_seconds"`
	RefreshExpiresIn int64  `json:"refresh_expires_in_seconds"`
}

type UserAccount struct {
	ID          uuid.UUID `json:"id"`
	Username    string    `json:"username"`
	Email       string    `json:"email"`
	IsActive    bool      `json:"is_active"`
	DisplayName string    `json:"display_name"`
	Bio         string    `json:"bio"`
	CountryCode string    `json:"country_code"`
	AvatarURL   string    `json:"avatar_url"`
	Rating      int32     `json:"rating"`
	GamesPlayed int32     `json:"games_played"`
	Wins        int32     `json:"wins"`
	Losses      int32     `json:"losses"`
	Draws       int32     `json:"draws"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	LastLoginAt time.Time `json:"last_login_at"`
}

type LeaderboardEntry struct {
	Rank        int       `json:"rank"`
	UserID      uuid.UUID `json:"user_id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	AvatarURL   string    `json:"avatar_url"`
	Rating      int32     `json:"rating"`
	GamesPlayed int32     `json:"games_played"`
	Wins        int32     `json:"wins"`
	Losses      int32     `json:"losses"`
	Draws       int32     `json:"draws"`
}

type UpdateMyProfileRequest struct {
	DisplayName string `json:"display_name" binding:"omitempty,max=80"`
	Bio         string `json:"bio" binding:"omitempty,max=500"`
	CountryCode string `json:"country_code" binding:"omitempty,len=2"`
	AvatarURL   string `json:"avatar_url" binding:"omitempty,url,max=500"`
}

type CreateGameRequest struct {
	OpponentID  string `json:"opponent_id" binding:"required,uuid"`
	TimeControl string `json:"time_control" binding:"required,max=30"`
	OpeningName string `json:"opening_name" binding:"omitempty,max=120"`
	InitialFEN  string `json:"initial_fen" binding:"omitempty,max=200"`
	IsRated     *bool  `json:"is_rated,omitempty"`
}

type GamePlayerResponse struct {
	ID          uuid.UUID `json:"id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	AvatarURL   string    `json:"avatar_url"`
	Rating      int32     `json:"rating"`
}

type FinishGameRequest struct {
	Result   string `json:"result" binding:"required,oneof=white_win black_win draw"`
	FinalFEN string `json:"final_fen" binding:"omitempty,max=200"`
	PGN      string `json:"pgn" binding:"omitempty,max=20000"`
}

type GameResponse struct {
	ID              uuid.UUID           `json:"id"`
	WhiteUserID     uuid.UUID           `json:"white_user_id"`
	BlackUserID     uuid.UUID           `json:"black_user_id"`
	WhitePlayer     *GamePlayerResponse `json:"white_player,omitempty"`
	BlackPlayer     *GamePlayerResponse `json:"black_player,omitempty"`
	Status          string              `json:"status"`
	Result          string              `json:"result"`
	IsRated         bool                `json:"is_rated"`
	OpeningName     string              `json:"opening_name"`
	TimeControl     string              `json:"time_control"`
	InitialFEN      string              `json:"initial_fen"`
	FinalFEN        string              `json:"final_fen"`
	PGN             string              `json:"pgn"`
	WhiteEloBefore  int32               `json:"white_elo_before"`
	BlackEloBefore  int32               `json:"black_elo_before"`
	WhiteEloAfter   int32               `json:"white_elo_after"`
	BlackEloAfter   int32               `json:"black_elo_after"`
	WhiteEloDelta   int32               `json:"white_elo_delta"`
	BlackEloDelta   int32               `json:"black_elo_delta"`
	WhiteTimeLeftMs int64               `json:"white_time_left_ms"`
	BlackTimeLeftMs int64               `json:"black_time_left_ms"`
	IncrementMs     int32               `json:"increment_ms"`
	TurnStartedAt   time.Time           `json:"turn_started_at"`
	CreatedAt       time.Time           `json:"created_at"`
	StartedAt       time.Time           `json:"started_at"`
	EndedAt         time.Time           `json:"ended_at"`
}

type GameStateResponse struct {
	Game            GameResponse      `json:"game"`
	MoveCount       int32             `json:"move_count"`
	LastMove        *GameMoveResponse `json:"last_move,omitempty"`
	Turn            string            `json:"turn"`
	MyColor         string            `json:"my_color"`
	IsMyTurn        bool              `json:"is_my_turn"`
	WhiteTimeLeftMs int64             `json:"white_time_left_ms"`
	BlackTimeLeftMs int64             `json:"black_time_left_ms"`
	ServerNow       time.Time         `json:"server_now"`
	TimeoutBy       string            `json:"timeout_by,omitempty"`
}

type GameSyncResponse struct {
	State      GameStateResponse  `json:"state"`
	SincePly   int32              `json:"since_ply"`
	LatestPly  int32              `json:"latest_ply"`
	HasUpdates bool               `json:"has_updates"`
	Moves      []GameMoveResponse `json:"moves"`
}

type PostChatMessageRequest struct {
	Message string `json:"message" binding:"required,min=1,max=500"`
}

const (
	RatingPreferenceNoRating     = "no_rating"
	RatingPreferenceSimilar      = "similar_rating"
	RatingPreferenceDoesntMatter = "doesnt_matter"
)

type JoinQueueRequest struct {
	RatingPreference string `json:"rating_preference" binding:"required,oneof=no_rating similar_rating doesnt_matter"`
	TimeControl      string `json:"time_control" binding:"required,max=30"`
}

type QueueEntryResponse struct {
	ID               uuid.UUID `json:"id"`
	UserID           uuid.UUID `json:"user_id"`
	RatingPreference string    `json:"rating_preference"`
	TimeControl      string    `json:"time_control"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type QueueJoinResponse struct {
	Status string              `json:"status"`
	Queue  *QueueEntryResponse `json:"queue,omitempty"`
	Game   *GameResponse       `json:"game,omitempty"`
}

type QueueStatusResponse struct {
	InQueue bool                `json:"in_queue"`
	Queue   *QueueEntryResponse `json:"queue,omitempty"`
}

type MakeMoveRequest struct {
	Move string `json:"move" binding:"required,min=2,max=20"`
}

type GameMoveResponse struct {
	ID           uuid.UUID `json:"id"`
	GameID       uuid.UUID `json:"game_id"`
	Ply          int32     `json:"ply"`
	PlayerUserID uuid.UUID `json:"player_user_id"`
	MoveUCI      string    `json:"move_uci"`
	MoveSAN      string    `json:"move_san"`
	FENAfter     string    `json:"fen_after"`
	CreatedAt    time.Time `json:"created_at"`
}

type MakeMoveResponse struct {
	Game         GameResponse     `json:"game"`
	Move         GameMoveResponse `json:"move"`
	AutoFinished bool             `json:"auto_finished"`
}

type GameStateSuccessResponse struct {
	Data GameStateResponse `json:"data"`
}

type GameSyncSuccessResponse struct {
	Data GameSyncResponse `json:"data"`
}

type ChatMessageResponse struct {
	ID          uuid.UUID `json:"id"`
	GameID      uuid.UUID `json:"game_id"`
	UserID      uuid.UUID `json:"user_id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	AvatarURL   string    `json:"avatar_url"`
	Message     string    `json:"message"`
	CreatedAt   time.Time `json:"created_at"`
}
