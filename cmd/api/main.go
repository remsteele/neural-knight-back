package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/remington/neural-knight-back/docs"
	"github.com/remington/neural-knight-back/internal/api/handlers"
	"github.com/remington/neural-knight-back/internal/auth"
	"github.com/remington/neural-knight-back/internal/config"
	"github.com/remington/neural-knight-back/internal/database"
	"github.com/remington/neural-knight-back/internal/repository"
	"github.com/remington/neural-knight-back/internal/server"
	"github.com/remington/neural-knight-back/internal/service"
)

// @title Neural Knight Chess API
// @version 1.0
// @description Modular Gin + Postgres + sqlc backend for chess gameplay, rating, history, and chat.
// @contact.name Neural Knight API
// @BasePath /
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	ctx := context.Background()
	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	defer pool.Close()

	store := repository.NewStore(pool)
	jwtManager := auth.NewJWTManager(cfg.JWTSecret, cfg.JWTIssuer, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	services := service.NewServices(store, jwtManager, cfg.BcryptCost)
	handler := handlers.New(services)
	router := server.NewRouter(jwtManager, store, handler, cfg.CORSAllowedOrigins)

	httpServer := &http.Server{
		Addr:              fmt.Sprintf(":%s", cfg.HTTPPort),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go runRefreshTokenCleanup(ctx, store)

	go func() {
		log.Printf("%s listening on :%s", cfg.AppName, cfg.HTTPPort)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server failed: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("server shutdown error: %v", err)
	}
}

func runRefreshTokenCleanup(ctx context.Context, store *repository.Store) {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			if err := store.Queries().DeleteExpiredRefreshTokens(ctx); err != nil {
				log.Printf("refresh token cleanup failed: %v", err)
			}
		case <-ctx.Done():
			return
		}
	}
}
