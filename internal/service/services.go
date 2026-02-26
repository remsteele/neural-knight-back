package service

import (
	"github.com/remington/neural-knight-back/internal/auth"
	"github.com/remington/neural-knight-back/internal/repository"
)

type Services struct {
	Auth  *AuthService
	User  *UserService
	Game  *GameService
	Chat  *ChatService
	Queue *QueueService
}

func NewServices(store *repository.Store, jwtManager *auth.JWTManager, bcryptCost int) *Services {
	validator := NewChessValidator()

	return &Services{
		Auth:  NewAuthService(store, jwtManager, bcryptCost),
		User:  NewUserService(store),
		Game:  NewGameService(store, validator),
		Chat:  NewChatService(store),
		Queue: NewQueueService(store),
	}
}
