package handlers

import "github.com/remington/neural-knight-back/internal/service"

type Handler struct {
	services *service.Services
}

func New(services *service.Services) *Handler {
	return &Handler{services: services}
}
