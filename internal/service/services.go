package service

import (
	"github.com/remington/neural-knight-back/internal/auth"
	"github.com/remington/neural-knight-back/internal/repository"
)

type Services struct {
	Auth *AuthService
	User *UserService
	Game *GameService
	Chat *ChatService
}

func NewServices(store *repository.Store, jwtManager *auth.JWTManager, bcryptCost int) *Services {
	return &Services{
		Auth: NewAuthService(store, jwtManager, bcryptCost),
		User: NewUserService(store),
		Game: NewGameService(store),
		Chat: NewChatService(store),
	}
}
