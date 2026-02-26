package server

import (
	swaggerfiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	"github.com/gin-gonic/gin"

	"github.com/remington/neural-knight-back/internal/api/handlers"
	"github.com/remington/neural-knight-back/internal/api/routes"
	"github.com/remington/neural-knight-back/internal/auth"
	"github.com/remington/neural-knight-back/internal/middleware"
	"github.com/remington/neural-knight-back/internal/repository"
)

func NewRouter(jwtManager *auth.JWTManager, store *repository.Store, handler *handlers.Handler, corsAllowedOrigins []string) *gin.Engine {
	router := gin.New()
	router.Use(gin.Logger())
	router.Use(gin.Recovery())
	router.Use(middleware.CORS(corsAllowedOrigins))

	routes.Register(router, handler, middleware.AuthRequired(jwtManager), middleware.TrackPresence(store))
	router.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerfiles.Handler))

	return router
}
