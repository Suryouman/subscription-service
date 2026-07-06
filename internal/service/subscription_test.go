package service_test

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	"subscription-service/internal/domain"
	"subscription-service/internal/service"
)

// fakeRepo is an in-memory implementation of service.Repository for tests.
type fakeRepo struct {
	cost int64
}

func (f *fakeRepo) Create(_ context.Context, s *domain.Subscription) (*domain.Subscription, error) {
	s.ID = 1
	return s, nil
}
func (f *fakeRepo) GetByID(context.Context, int64) (*domain.Subscription, error) {
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) List(context.Context, domain.ListFilter) ([]domain.Subscription, error) {
	return nil, nil
}
func (f *fakeRepo) Update(context.Context, int64, *domain.Subscription) (*domain.Subscription, error) {
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) Delete(context.Context, int64) error { return nil }
func (f *fakeRepo) CalculateCost(context.Context, domain.CostFilter) (int64, error) {
	return f.cost, nil
}

func newService(r service.Repository) *service.SubscriptionService {
	return service.NewSubscriptionService(r, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestCreate_ValidationError(t *testing.T) {
	svc := newService(&fakeRepo{})
	if _, err := svc.Create(context.Background(), domain.Subscription{}); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestCreate_OK(t *testing.T) {
	svc := newService(&fakeRepo{})
	start, _ := domain.ParseMonthYear("07-2025")
	sub := domain.Subscription{
		ServiceName: "Netflix",
		Price:       500,
		UserID:      uuid.New(),
		StartDate:   start,
	}
	got, err := svc.Create(context.Background(), sub)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != 1 {
		t.Fatalf("expected id 1, got %d", got.ID)
	}
}

func TestCalculateCost_InvalidWindow(t *testing.T) {
	svc := newService(&fakeRepo{cost: 100})
	from, _ := domain.ParseMonthYear("12-2025")
	to, _ := domain.ParseMonthYear("01-2025")
	if _, err := svc.CalculateCost(context.Background(), domain.CostFilter{From: &from, To: &to}); err == nil {
		t.Fatal("expected error when 'to' precedes 'from'")
	}
}
