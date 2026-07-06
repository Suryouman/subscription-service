package handler

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"subscription-service/internal/domain"
)

// Service is the business-logic contract, implemented by *service.SubscriptionService.
type Service interface {
	Create(ctx context.Context, sub domain.Subscription) (*domain.Subscription, error)
	GetByID(ctx context.Context, id int64) (*domain.Subscription, error)
	List(ctx context.Context, filter domain.ListFilter) ([]domain.Subscription, error)
	Update(ctx context.Context, id int64, sub domain.Subscription) (*domain.Subscription, error)
	Delete(ctx context.Context, id int64) error
	CalculateCost(ctx context.Context, filter domain.CostFilter) (int64, error)
}

// NewRouter builds the application HTTP router.
func NewRouter(service Service, log *slog.Logger) http.Handler {
	h := NewSubscriptionHandler(service)

	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(requestLogger(log))
	r.Use(recoverer(log))
	r.Use(middleware.Timeout(30 * time.Second))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Get("/swagger", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/swagger/", http.StatusMovedPermanently)
	})
	r.Get("/swagger/*", SwaggerHandler())

	r.Route("/api/v1/subscriptions", func(r chi.Router) {
		r.Post("/", h.Create)
		r.Get("/", h.List)
		r.Get("/cost", h.CalculateCost) // static segment must be registered before {id}
		r.Get("/{id}", h.GetByID)
		r.Put("/{id}", h.Update)
		r.Delete("/{id}", h.Delete)
	})

	return r
}
