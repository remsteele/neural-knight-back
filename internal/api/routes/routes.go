package routes

import (
	"github.com/gin-gonic/gin"

	"github.com/remington/neural-knight-back/internal/api/handlers"
)

func Register(router *gin.Engine, h *handlers.Handler, authMiddleware gin.HandlerFunc) {
	router.GET("/health", h.Health)

	v1 := router.Group("/api/v1")
	{
		authGroup := v1.Group("/auth")
		{
			authGroup.POST("/register", h.Register)
			authGroup.POST("/login", h.Login)
			authGroup.POST("/refresh", h.Refresh)
		}

		protected := v1.Group("/")
		protected.Use(authMiddleware)
		{
			authProtected := protected.Group("/auth")
			{
				authProtected.POST("/logout", h.Logout)
				authProtected.POST("/logout-all", h.LogoutAll)
				authProtected.GET("/me", h.Me)
			}

			users := protected.Group("/users")
			{
				users.GET("/:id", h.GetUser)
				users.PATCH("/me/profile", h.UpdateMyProfile)
				users.GET("/leaderboard", h.Leaderboard)
			}

			games := protected.Group("/games")
			{
				games.POST("", h.CreateGame)
				games.GET("", h.ListGames)
				games.GET("/:id", h.GetGame)
				games.GET("/:id/state", h.GetGameState)
				games.GET("/:id/sync", h.SyncGame)
				games.GET("/:id/moves", h.ListMoves)
				games.POST("/:id/moves", h.MakeMove)
				games.POST("/:id/finish", h.FinishGame)
				games.POST("/:id/resign", h.ResignGame)
				games.POST("/:id/abort", h.AbortGame)
				games.GET("/:id/chat", h.ListChatMessages)
				games.POST("/:id/chat", h.PostChatMessage)
			}

			queue := protected.Group("/queue")
			{
				queue.POST("/join", h.JoinQueue)
				queue.GET("/status", h.QueueStatus)
				queue.POST("/leave", h.LeaveQueue)
			}
		}
	}
}
