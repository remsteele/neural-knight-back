package models

import (
	"github.com/remington/neural-knight-back/internal/db"
	"github.com/remington/neural-knight-back/internal/util"
)

func ToUserAccount(user db.User, profile db.UserProfile, rating db.UserRating) UserAccount {
	return UserAccount{
		ID:          user.ID,
		Username:    user.Username,
		Email:       user.Email,
		IsActive:    user.IsActive,
		DisplayName: profile.DisplayName,
		Bio:         profile.Bio,
		CountryCode: profile.CountryCode,
		AvatarURL:   profile.AvatarUrl,
		Rating:      rating.Rating,
		GamesPlayed: rating.GamesPlayed,
		Wins:        rating.Wins,
		Losses:      rating.Losses,
		Draws:       rating.Draws,
		CreatedAt:   util.TimeFromPG(user.CreatedAt),
		UpdatedAt:   util.TimeFromPG(user.UpdatedAt),
		LastLoginAt: util.TimeFromPG(user.LastLoginAt),
	}
}

func ToGameResponse(game db.Game) GameResponse {
	return GameResponse{
		ID:              game.ID,
		WhiteUserID:     game.WhiteUserID,
		BlackUserID:     game.BlackUserID,
		Status:          game.Status,
		Result:          game.Result,
		IsRated:         game.IsRated,
		OpeningName:     game.OpeningName,
		TimeControl:     game.TimeControl,
		InitialFEN:      game.InitialFen,
		FinalFEN:        game.FinalFen,
		PGN:             game.Pgn,
		WhiteEloBefore:  game.WhiteEloBefore,
		BlackEloBefore:  game.BlackEloBefore,
		WhiteEloAfter:   game.WhiteEloAfter,
		BlackEloAfter:   game.BlackEloAfter,
		WhiteEloDelta:   game.WhiteEloDelta,
		BlackEloDelta:   game.BlackEloDelta,
		WhiteTimeLeftMs: game.WhiteTimeLeftMs,
		BlackTimeLeftMs: game.BlackTimeLeftMs,
		IncrementMs:     game.IncrementMs,
		TurnStartedAt:   util.TimeFromPG(game.TurnStartedAt),
		CreatedAt:       util.TimeFromPG(game.CreatedAt),
		StartedAt:       util.TimeFromPG(game.StartedAt),
		EndedAt:         util.TimeFromPG(game.EndedAt),
	}
}

func ToChatMessageResponse(row db.ListGameChatMessagesRow) ChatMessageResponse {
	return ChatMessageResponse{
		ID:          row.ID,
		GameID:      row.GameID,
		UserID:      row.UserID,
		Username:    row.Username,
		DisplayName: row.DisplayName,
		AvatarURL:   row.AvatarUrl,
		Message:     row.Message,
		CreatedAt:   util.TimeFromPG(row.CreatedAt),
	}
}

func ToQueueEntryResponse(entry db.MatchmakingQueueEntry) QueueEntryResponse {
	return QueueEntryResponse{
		ID:               entry.ID,
		UserID:           entry.UserID,
		RatingPreference: entry.RatingPreference,
		TimeControl:      entry.TimeControl,
		CreatedAt:        util.TimeFromPG(entry.CreatedAt),
		UpdatedAt:        util.TimeFromPG(entry.UpdatedAt),
	}
}

func ToGameMoveResponse(move db.GameMove) GameMoveResponse {
	return GameMoveResponse{
		ID:           move.ID,
		GameID:       move.GameID,
		Ply:          move.Ply,
		PlayerUserID: move.PlayerUserID,
		MoveUCI:      move.MoveUci,
		MoveSAN:      move.MoveSan,
		FENAfter:     move.FenAfter,
		CreatedAt:    util.TimeFromPG(move.CreatedAt),
	}
}
