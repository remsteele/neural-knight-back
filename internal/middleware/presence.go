package middleware

import (
	"log"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/remington/neural-knight-back/internal/repository"
)

func TrackPresence(store *repository.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		userIDRaw, ok := c.Get(userIDContextKey)
		if ok {
			if userID, castOK := userIDRaw.(uuid.UUID); castOK {
				if _, err := store.Queries().UpsertUserPresence(c.Request.Context(), userID); err != nil {
					log.Printf("presence update failed for user %s: %v", userID, err)
				}
			}
		}
		c.Next()
	}
}
