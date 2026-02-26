package routes

import (
	"github.com/gin-gonic/gin"

	"github.com/remington/neural-knight-back/internal/api/handlers"
)

func Register(router *gin.Engine, h *handlers.Handler, authMiddleware gin.HandlerFunc, presenceMiddleware gin.HandlerFunc) {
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
		protected.Use(authMiddleware, presenceMiddleware)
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
				games.POST("/:id/rematch", h.RequestRematch)
				games.GET("/:id/chat", h.ListChatMessages)
				games.POST("/:id/chat", h.PostChatMessage)
			}

			queue := protected.Group("/queue")
			{
				queue.POST("/join", h.JoinQueue)
				queue.GET("/status", h.QueueStatus)
				queue.POST("/leave", h.LeaveQueue)
			}

			friends := protected.Group("/friends")
			{
				friends.GET("", h.ListFriends)
				friends.GET("/overview", h.FriendsOverview)
				friends.GET("/requests", h.ListFriendRequests)
				friends.POST("/requests", h.SendFriendRequest)
				friends.POST("/requests/:id/accept", h.AcceptFriendRequest)
				friends.POST("/requests/:id/decline", h.DeclineFriendRequest)
				friends.DELETE("/:id", h.RemoveFriend)
			}

			challenges := protected.Group("/challenges")
			{
				challenges.GET("", h.ListChallenges)
				challenges.POST("", h.CreateChallenge)
				challenges.POST("/:id/accept", h.AcceptChallenge)
				challenges.POST("/:id/decline", h.DeclineChallenge)
				challenges.POST("/:id/cancel", h.CancelChallenge)
			}

			notifications := protected.Group("/notifications")
			{
				notifications.GET("", h.ListNotifications)
				notifications.POST("/read-all", h.MarkAllNotificationsRead)
				notifications.POST("/:id/read", h.MarkNotificationRead)
			}
		}
	}
}
