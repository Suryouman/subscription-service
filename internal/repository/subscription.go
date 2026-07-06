package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"subscription-service/internal/domain"
)

// SubscriptionRepository persists subscriptions in PostgreSQL.
type SubscriptionRepository struct {
	db *sql.DB
}

// NewSubscriptionRepository wires the repository to a database handle.
func NewSubscriptionRepository(db *sql.DB) *SubscriptionRepository {
	return &SubscriptionRepository{db: db}
}

// subscriptionColumns keeps the SELECT/INSERT/UPDATE scan order consistent.
const subscriptionColumns = `id, service_name, price, user_id, start_date, end_date, created_at, updated_at`

// rowScanner is satisfied by both *sql.Row and *sql.Rows.
type rowScanner interface {
	Scan(dest ...any) error
}

// scanSubscription reads a single row into a domain.Subscription.
func scanSubscription(row rowScanner) (*domain.Subscription, error) {
	var (
		s   domain.Subscription
		end domain.MonthYear // NULL end_date scans into the zero value
	)
	err := row.Scan(
		&s.ID,
		&s.ServiceName,
		&s.Price,
		&s.UserID,
		&s.StartDate,
		&end,
		&s.CreatedAt,
		&s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if !end.IsZero() {
		s.EndDate = &end
	}
	return &s, nil
}

// Create inserts a new subscription and returns the stored row.
func (r *SubscriptionRepository) Create(ctx context.Context, sub *domain.Subscription) (*domain.Subscription, error) {
	const query = `
INSERT INTO subscriptions (service_name, price, user_id, start_date, end_date)
VALUES ($1, $2, $3, $4, $5)
RETURNING ` + subscriptionColumns

	created, err := scanSubscription(r.db.QueryRowContext(ctx, query,
		sub.ServiceName, sub.Price, sub.UserID, sub.StartDate, nullableMonth(sub.EndDate),
	))
	if err != nil {
		return nil, fmt.Errorf("insert subscription: %w", err)
	}
	return created, nil
}

// GetByID returns a subscription by its identifier or domain.ErrNotFound.
func (r *SubscriptionRepository) GetByID(ctx context.Context, id int64) (*domain.Subscription, error) {
	const query = `SELECT ` + subscriptionColumns + ` FROM subscriptions WHERE id = $1`

	sub, err := scanSubscription(r.db.QueryRowContext(ctx, query, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("select subscription: %w", err)
	}
	return sub, nil
}

// List returns subscriptions matching the filter, ordered by id.
func (r *SubscriptionRepository) List(ctx context.Context, f domain.ListFilter) ([]domain.Subscription, error) {
	const query = `
SELECT ` + subscriptionColumns + `
FROM subscriptions
WHERE ($1::uuid IS NULL OR user_id = $1::uuid)
  AND ($2::text IS NULL OR service_name = $2::text)
ORDER BY id
LIMIT $3 OFFSET $4`

	rows, err := r.db.QueryContext(ctx, query,
		nullableUUID(f.UserID), nullableString(f.ServiceName), f.Limit, f.Offset,
	)
	if err != nil {
		return nil, fmt.Errorf("list subscriptions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]domain.Subscription, 0)
	for rows.Next() {
		sub, err := scanSubscription(rows)
		if err != nil {
			return nil, fmt.Errorf("scan subscription: %w", err)
		}
		items = append(items, *sub)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate subscriptions: %w", err)
	}
	return items, nil
}

// Update replaces an existing subscription or returns domain.ErrNotFound.
func (r *SubscriptionRepository) Update(ctx context.Context, id int64, sub *domain.Subscription) (*domain.Subscription, error) {
	const query = `
UPDATE subscriptions
SET service_name = $2, price = $3, user_id = $4, start_date = $5, end_date = $6, updated_at = now()
WHERE id = $1
RETURNING ` + subscriptionColumns

	updated, err := scanSubscription(r.db.QueryRowContext(ctx, query,
		id, sub.ServiceName, sub.Price, sub.UserID, sub.StartDate, nullableMonth(sub.EndDate),
	))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("update subscription: %w", err)
	}
	return updated, nil
}

// Delete removes a subscription by its identifier or returns domain.ErrNotFound.
func (r *SubscriptionRepository) Delete(ctx context.Context, id int64) error {
	const query = `DELETE FROM subscriptions WHERE id = $1`

	res, err := r.db.ExecContext(ctx, query, id)
	if err != nil {
		return fmt.Errorf("delete subscription: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("rows affected: %w", err)
	}
	if affected == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// CalculateCost sums price * (active months within the intersection of each
// subscription's lifetime and the [from, to] window). A missing "from" means
// "since the subscription started"; a missing "to" means "through this month".
func (r *SubscriptionRepository) CalculateCost(ctx context.Context, f domain.CostFilter) (int64, error) {
	const query = `
SELECT COALESCE(SUM(
    price * (
        (EXTRACT(YEAR FROM eff_end)  - EXTRACT(YEAR FROM eff_start)) * 12
      + (EXTRACT(MONTH FROM eff_end) - EXTRACT(MONTH FROM eff_start))
      + 1
    )
), 0)::bigint AS total
FROM (
    SELECT
        price,
        GREATEST(start_date, COALESCE($1::date, start_date)) AS eff_start,
        LEAST(
            COALESCE(end_date, COALESCE($2::date, date_trunc('month', CURRENT_DATE)::date)),
            COALESCE($2::date, date_trunc('month', CURRENT_DATE)::date)
        ) AS eff_end
    FROM subscriptions
    WHERE ($3::uuid IS NULL OR user_id = $3::uuid)
      AND ($4::text IS NULL OR service_name = $4::text)
) windowed
WHERE eff_start <= eff_end`

	var total int64
	err := r.db.QueryRowContext(ctx, query,
		nullableMonth(f.From),
		nullableMonth(f.To),
		nullableUUID(f.UserID),
		nullableString(f.ServiceName),
	).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("calculate cost: %w", err)
	}
	return total, nil
}

// nullable* helpers return untyped nil for absent optional values.

func nullableMonth(m *domain.MonthYear) any {
	if m == nil || m.IsZero() {
		return nil
	}
	return *m
}

func nullableUUID(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return *id
}

func nullableString(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}
