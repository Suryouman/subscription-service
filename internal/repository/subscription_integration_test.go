//go:build integration

// Package repository_test exercises the PostgreSQL repository against a real
// database. These tests are guarded by the "integration" build tag so the
// default `go test ./...` (unit) run stays hermetic and DB-free.
//
// Run them with a live Postgres:
//
//	make test-integration
//
// or directly:
//
//	POSTGRES_HOST=localhost POSTGRES_PORT=5432 \
//	  go test -tags=integration ./internal/repository/... -count=1
package repository_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/lib/pq" // registers the "postgres" driver

	"subscription-service/internal/domain"
	"subscription-service/internal/repository"
)

// dsn builds a lib/pq connection string from the environment, falling back to
// the docker-compose defaults so a local `docker compose up db` just works.
func dsn() string {
	if v := os.Getenv("TEST_DATABASE_URL"); v != "" {
		return v
	}
	get := func(key, def string) string {
		if v := os.Getenv(key); v != "" {
			return v
		}
		return def
	}
	return fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		get("POSTGRES_HOST", "localhost"),
		get("POSTGRES_PORT", "5432"),
		get("POSTGRES_USER", "postgres"),
		get("POSTGRES_PASSWORD", "postgres"),
		get("POSTGRES_DB", "subscriptions"),
		get("POSTGRES_SSLMODE", "disable"),
	)
}

// setupDB opens a connection, waits for the database to accept connections,
// applies the schema migration, and registers cleanup.
func setupDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("postgres", dsn())
	if err != nil {
		t.Fatalf("open db: %v", err)
	}

	var pingErr error
	for i := 0; i < 30; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		pingErr = db.PingContext(ctx)
		cancel()
		if pingErr == nil {
			break
		}
		time.Sleep(time.Second)
	}
	if pingErr != nil {
		_ = db.Close()
		t.Fatalf("database not reachable: %v", pingErr)
	}

	applyMigration(t, db)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// applyMigration runs the idempotent up migration (CREATE TABLE IF NOT EXISTS).
func applyMigration(t *testing.T, db *sql.DB) {
	t.Helper()
	path := filepath.Join("..", "..", "migrations", "000001_init.up.sql")
	stmt, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read migration %s: %v", path, err)
	}
	if _, err := db.Exec(string(stmt)); err != nil {
		t.Fatalf("apply migration: %v", err)
	}
}

// truncate resets the table so each test starts from a clean slate.
func truncate(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec("TRUNCATE subscriptions RESTART IDENTITY"); err != nil {
		t.Fatalf("truncate: %v", err)
	}
}

func mustMonth(t *testing.T, s string) domain.MonthYear {
	t.Helper()
	m, err := domain.ParseMonthYear(s)
	if err != nil {
		t.Fatalf("parse month %q: %v", s, err)
	}
	return m
}

func TestIntegration_SubscriptionCRUD(t *testing.T) {
	db := setupDB(t)
	truncate(t, db)
	repo := repository.NewSubscriptionRepository(db)
	ctx := context.Background()

	userID := uuid.New()
	start := mustMonth(t, "01-2025")

	created, err := repo.Create(ctx, &domain.Subscription{
		ServiceName: "Netflix",
		Price:       500,
		UserID:      userID,
		StartDate:   start,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.ID == 0 {
		t.Fatal("expected a non-zero id after insert")
	}

	got, err := repo.GetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("get by id: %v", err)
	}
	if got.ServiceName != "Netflix" || got.Price != 500 || got.UserID != userID {
		t.Fatalf("unexpected row: %+v", got)
	}

	end := mustMonth(t, "06-2025")
	updated, err := repo.Update(ctx, created.ID, &domain.Subscription{
		ServiceName: "Netflix Premium",
		Price:       700,
		UserID:      userID,
		StartDate:   start,
		EndDate:     &end,
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Price != 700 || updated.ServiceName != "Netflix Premium" {
		t.Fatalf("update did not persist: %+v", updated)
	}
	if updated.EndDate == nil || updated.EndDate.String() != "06-2025" {
		t.Fatalf("end_date not persisted: %+v", updated.EndDate)
	}

	if err := repo.Delete(ctx, created.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := repo.GetByID(ctx, created.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
	if err := repo.Delete(ctx, created.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound deleting a missing row, got %v", err)
	}
}

func TestIntegration_ListWithFilters(t *testing.T) {
	db := setupDB(t)
	truncate(t, db)
	repo := repository.NewSubscriptionRepository(db)
	ctx := context.Background()

	alice, bob := uuid.New(), uuid.New()
	start := mustMonth(t, "01-2025")
	seed := []domain.Subscription{
		{ServiceName: "Netflix", Price: 500, UserID: alice, StartDate: start},
		{ServiceName: "Spotify", Price: 300, UserID: alice, StartDate: start},
		{ServiceName: "Netflix", Price: 500, UserID: bob, StartDate: start},
	}
	for i := range seed {
		if _, err := repo.Create(ctx, &seed[i]); err != nil {
			t.Fatalf("seed row %d: %v", i, err)
		}
	}

	all, err := repo.List(ctx, domain.ListFilter{Limit: 50})
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("expected 3 rows, got %d", len(all))
	}

	svc := "Netflix"
	byService, err := repo.List(ctx, domain.ListFilter{ServiceName: &svc, Limit: 50})
	if err != nil {
		t.Fatalf("list by service: %v", err)
	}
	if len(byService) != 2 {
		t.Fatalf("expected 2 Netflix rows, got %d", len(byService))
	}

	byUser, err := repo.List(ctx, domain.ListFilter{UserID: &alice, Limit: 50})
	if err != nil {
		t.Fatalf("list by user: %v", err)
	}
	if len(byUser) != 2 {
		t.Fatalf("expected 2 rows for alice, got %d", len(byUser))
	}

	page, err := repo.List(ctx, domain.ListFilter{Limit: 1, Offset: 1})
	if err != nil {
		t.Fatalf("list paginated: %v", err)
	}
	if len(page) != 1 {
		t.Fatalf("expected 1 row on page, got %d", len(page))
	}
}

func TestIntegration_CalculateCost(t *testing.T) {
	db := setupDB(t)
	truncate(t, db)
	repo := repository.NewSubscriptionRepository(db)
	ctx := context.Background()

	user := uuid.New()
	start := mustMonth(t, "01-2025")
	end := mustMonth(t, "12-2025")
	if _, err := repo.Create(ctx, &domain.Subscription{
		ServiceName: "Netflix",
		Price:       400,
		UserID:      user,
		StartDate:   start,
		EndDate:     &end,
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	from := mustMonth(t, "01-2025")
	to := mustMonth(t, "12-2025")
	total, err := repo.CalculateCost(ctx, domain.CostFilter{From: &from, To: &to})
	if err != nil {
		t.Fatalf("calculate cost: %v", err)
	}
	if total != 4800 { // 400 RUB * 12 months
		t.Fatalf("expected 4800, got %d", total)
	}

	toHalf := mustMonth(t, "06-2025")
	half, err := repo.CalculateCost(ctx, domain.CostFilter{From: &from, To: &toHalf})
	if err != nil {
		t.Fatalf("calculate half-year cost: %v", err)
	}
	if half != 2400 { // 400 RUB * 6 months
		t.Fatalf("expected 2400, got %d", half)
	}
}
