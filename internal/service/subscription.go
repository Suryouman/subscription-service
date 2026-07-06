// Package service holds the business logic, depending only on the domain and on
// a Repository interface it defines itself (dependency inversion).
package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"subscription-service/internal/domain"
)

// Repository is the persistence contract, implemented by the PostgreSQL repository.
type Repository interface {
	Create(ctx context.Context, sub *domain.Subscription) (*domain.Subscription, error)
	GetByID(ctx context.Context, id int64) (*domain.Subscription, error)
	List(ctx context.Context, filter domain.ListFilter) ([]domain.Subscription, error)
	Update(ctx context.Context, id int64, sub *domain.Subscription) (*domain.Subscription, error)
	Delete(ctx context.Context, id int64) error
	CalculateCost(ctx context.Context, filter domain.CostFilter) (int64, error)
}

// SubscriptionService implements the business logic for subscriptions.
type SubscriptionService struct {
	repo Repository
	log  *slog.Logger
}

// NewSubscriptionService constructs the service.
func NewSubscriptionService(repo Repository, log *slog.Logger) *SubscriptionService {
	return &SubscriptionService{repo: repo, log: log}
}

// Create validates and stores a new subscription.
func (s *SubscriptionService) Create(ctx context.Context, sub domain.Subscription) (*domain.Subscription, error) {
	if err := sub.Validate(); err != nil {
		return nil, err
	}
	created, err := s.repo.Create(ctx, &sub)
	if err != nil {
		s.log.ErrorContext(ctx, "failed to create subscription", "error", err)
		return nil, err
	}
	s.log.InfoContext(ctx, "subscription created",
		"id", created.ID, "service_name", created.ServiceName, "user_id", created.UserID)
	return created, nil
}

// GetByID returns a subscription by its identifier.
func (s *SubscriptionService) GetByID(ctx context.Context, id int64) (*domain.Subscription, error) {
	return s.repo.GetByID(ctx, id)
}

// List returns subscriptions matching the filter.
func (s *SubscriptionService) List(ctx context.Context, filter domain.ListFilter) ([]domain.Subscription, error) {
	return s.repo.List(ctx, filter)
}

// Update validates and replaces an existing subscription.
func (s *SubscriptionService) Update(ctx context.Context, id int64, sub domain.Subscription) (*domain.Subscription, error) {
	if err := sub.Validate(); err != nil {
		return nil, err
	}
	updated, err := s.repo.Update(ctx, id, &sub)
	if err != nil {
		if !errors.Is(err, domain.ErrNotFound) {
			s.log.ErrorContext(ctx, "failed to update subscription", "id", id, "error", err)
		}
		return nil, err
	}
	s.log.InfoContext(ctx, "subscription updated", "id", updated.ID)
	return updated, nil
}

// Delete removes a subscription by its identifier.
func (s *SubscriptionService) Delete(ctx context.Context, id int64) error {
	if err := s.repo.Delete(ctx, id); err != nil {
		if !errors.Is(err, domain.ErrNotFound) {
			s.log.ErrorContext(ctx, "failed to delete subscription", "id", id, "error", err)
		}
		return err
	}
	s.log.InfoContext(ctx, "subscription deleted", "id", id)
	return nil
}

// CalculateCost returns the total accrued cost over the filter's window.
func (s *SubscriptionService) CalculateCost(ctx context.Context, filter domain.CostFilter) (int64, error) {
	if filter.From != nil && filter.To != nil && filter.To.Before(filter.From.Time) {
		return 0, fmt.Errorf("%w: 'to' must be on or after 'from'", domain.ErrValidation)
	}
	total, err := s.repo.CalculateCost(ctx, filter)
	if err != nil {
		s.log.ErrorContext(ctx, "failed to calculate cost", "error", err)
		return 0, err
	}
	s.log.InfoContext(ctx, "cost calculated", "total", total)
	return total, nil
}
