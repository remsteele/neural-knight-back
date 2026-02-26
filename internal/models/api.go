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

type SocialUserResponse struct {
	UserID      uuid.UUID `json:"user_id"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	AvatarURL   string    `json:"avatar_url"`
	Rating      int32     `json:"rating"`
	IsOnline    bool      `json:"is_online"`
	LastSeenAt  time.Time `json:"last_seen_at"`
}

type SendFriendRequestRequest struct {
	Username string `json:"username" binding:"required,min=3,max=40"`
}

type FriendRequestResponse struct {
	ID          uuid.UUID          `json:"id"`
	Status      string             `json:"status"`
	Requester   SocialUserResponse `json:"requester"`
	Receiver    SocialUserResponse `json:"receiver"`
	CreatedAt   time.Time          `json:"created_at"`
	UpdatedAt   time.Time          `json:"updated_at"`
	RespondedAt time.Time          `json:"responded_at"`
}

type FriendResponse struct {
	FriendshipID uuid.UUID          `json:"friendship_id"`
	Friend       SocialUserResponse `json:"friend"`
	ConnectedAt  time.Time          `json:"connected_at"`
}

type CreateChallengeRequest struct {
	OpponentID   string `json:"opponent_id" binding:"required,uuid"`
	TimeControl  string `json:"time_control" binding:"omitempty,max=30"`
	OpeningName  string `json:"opening_name" binding:"omitempty,max=120"`
	InitialFEN   string `json:"initial_fen" binding:"omitempty,max=200"`
	IsRated      *bool  `json:"is_rated,omitempty"`
	SourceGameID string `json:"source_game_id" binding:"omitempty,uuid"`
}

type CreateRematchRequest struct {
	TimeControl string `json:"time_control" binding:"omitempty,max=30"`
	IsRated     *bool  `json:"is_rated,omitempty"`
}

type ChallengeResponse struct {
	ID           uuid.UUID          `json:"id"`
	Status       string             `json:"status"`
	TimeControl  string             `json:"time_control"`
	OpeningName  string             `json:"opening_name"`
	InitialFEN   string             `json:"initial_fen"`
	IsRated      bool               `json:"is_rated"`
	SourceGameID uuid.UUID          `json:"source_game_id"`
	CreatedAt    time.Time          `json:"created_at"`
	UpdatedAt    time.Time          `json:"updated_at"`
	RespondedAt  time.Time          `json:"responded_at"`
	ExpiresAt    time.Time          `json:"expires_at"`
	Challenger   SocialUserResponse `json:"challenger"`
	Challengee   SocialUserResponse `json:"challengee"`
}

type NotificationResponse struct {
	ID              uuid.UUID           `json:"id"`
	Kind            string              `json:"kind"`
	Title           string              `json:"title"`
	Message         string              `json:"message"`
	Actor           *SocialUserResponse `json:"actor,omitempty"`
	FriendRequestID uuid.UUID           `json:"friend_request_id"`
	ChallengeID     uuid.UUID           `json:"challenge_id"`
	GameID          uuid.UUID           `json:"game_id"`
	IsRead          bool                `json:"is_read"`
	CreatedAt       time.Time           `json:"created_at"`
	ReadAt          time.Time           `json:"read_at"`
}

type NotificationsResponse struct {
	Items       []NotificationResponse `json:"items"`
	Limit       int32                  `json:"limit"`
	Offset      int32                  `json:"offset"`
	UnreadCount int64                  `json:"unread_count"`
}

type SocialOverviewResponse struct {
	Friends             []FriendResponse        `json:"friends"`
	IncomingRequests    []FriendRequestResponse `json:"incoming_requests"`
	OutgoingRequests    []FriendRequestResponse `json:"outgoing_requests"`
	IncomingChallenges  []ChallengeResponse     `json:"incoming_challenges"`
	OutgoingChallenges  []ChallengeResponse     `json:"outgoing_challenges"`
	UnreadNotifications int64                   `json:"unread_notifications"`
}

type FriendRequestsResponse struct {
	Incoming []FriendRequestResponse `json:"incoming"`
	Outgoing []FriendRequestResponse `json:"outgoing"`
	Limit    int32                   `json:"limit"`
	Offset   int32                   `json:"offset"`
}

type ChallengeListResponse struct {
	Incoming []ChallengeResponse `json:"incoming"`
	Outgoing []ChallengeResponse `json:"outgoing"`
	Limit    int32               `json:"limit"`
	Offset   int32               `json:"offset"`
}

type ChallengeActionResponse struct {
	Challenge ChallengeResponse `json:"challenge"`
	Game      *GameResponse     `json:"game,omitempty"`
}

const (
	NotificationKindFriendRequest         = "friend_request"
	NotificationKindFriendRequestAccepted = "friend_request_accepted"
	NotificationKindFriendRequestDeclined = "friend_request_declined"
	NotificationKindChallengeReceived     = "challenge_received"
	NotificationKindChallengeAccepted     = "challenge_accepted"
	NotificationKindChallengeDeclined     = "challenge_declined"
	NotificationKindRematchReceived       = "rematch_received"
	NotificationKindRematchAccepted       = "rematch_accepted"
)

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

const (
	FriendRequestStatusPending  = "pending"
	FriendRequestStatusAccepted = "accepted"
	FriendRequestStatusDeclined = "declined"
	FriendRequestStatusCanceled = "canceled"

	ChallengeStatusPending  = "pending"
	ChallengeStatusAccepted = "accepted"
	ChallengeStatusDeclined = "declined"
	ChallengeStatusCanceled = "canceled"
	ChallengeStatusExpired  = "expired"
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
