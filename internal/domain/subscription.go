// Package domain contains the core business entities and rules.
package domain

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Sentinel errors mapped to HTTP status codes in the transport layer.
var (
	ErrNotFound   = errors.New("subscription not found")
	ErrValidation = errors.New("validation failed")
)

const monthYearLayout = "01-2006"

// MonthYear is a calendar month, serialized as "MM-YYYY" and stored as a DATE.
type MonthYear struct {
	time.Time
}

// ParseMonthYear parses a "MM-YYYY" string into a MonthYear.
func ParseMonthYear(s string) (MonthYear, error) {
	t, err := time.Parse(monthYearLayout, strings.TrimSpace(s))
	if err != nil {
		return MonthYear{}, fmt.Errorf("invalid date %q: expected format MM-YYYY", s)
	}
	return MonthYear{Time: t}, nil
}

// IsZero reports whether the value is unset.
func (m MonthYear) IsZero() bool { return m.Time.IsZero() }

// String renders the value as "MM-YYYY", or "" for the zero value.
func (m MonthYear) String() string {
	if m.IsZero() {
		return ""
	}
	return m.Time.Format(monthYearLayout)
}

// MarshalJSON encodes the value as a JSON string "MM-YYYY" (null when unset).
func (m MonthYear) MarshalJSON() ([]byte, error) {
	if m.IsZero() {
		return []byte("null"), nil
	}
	return []byte(`"` + m.Time.Format(monthYearLayout) + `"`), nil
}

// UnmarshalJSON decodes a JSON string "MM-YYYY".
func (m *MonthYear) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		m.Time = time.Time{}
		return nil
	}
	parsed, err := ParseMonthYear(s)
	if err != nil {
		return err
	}
	m.Time = parsed.Time
	return nil
}

// Value implements driver.Valuer so the value can be written to a DATE column.
func (m MonthYear) Value() (driver.Value, error) {
	if m.IsZero() {
		return nil, nil
	}
	return m.Time, nil
}

// Scan implements sql.Scanner so a DATE column can be read into the value.
func (m *MonthYear) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		m.Time = time.Time{}
	case time.Time:
		m.Time = v
	default:
		return fmt.Errorf("cannot scan %T into MonthYear", src)
	}
	return nil
}

// Subscription is a user's paid subscription to a service.
type Subscription struct {
	ID          int64
	ServiceName string
	Price       int // whole rubles
	UserID      uuid.UUID
	StartDate   MonthYear
	EndDate     *MonthYear // nil means open-ended
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Validate enforces the domain invariants.
func (s Subscription) Validate() error {
	var problems []string
	if strings.TrimSpace(s.ServiceName) == "" {
		problems = append(problems, "service_name must not be empty")
	}
	if s.Price < 0 {
		problems = append(problems, "price must be a non-negative integer")
	}
	if s.UserID == uuid.Nil {
		problems = append(problems, "user_id must be a valid UUID")
	}
	if s.StartDate.IsZero() {
		problems = append(problems, "start_date is required")
	}
	if s.EndDate != nil && !s.EndDate.IsZero() && s.EndDate.Before(s.StartDate.Time) {
		problems = append(problems, "end_date must be on or after start_date")
	}
	if len(problems) > 0 {
		return fmt.Errorf("%w: %s", ErrValidation, strings.Join(problems, "; "))
	}
	return nil
}

// ListFilter narrows a List query.
type ListFilter struct {
	UserID      *uuid.UUID
	ServiceName *string
	Limit       int
	Offset      int
}

// CostFilter narrows the cost aggregation; From and To bound the accrual window.
type CostFilter struct {
	UserID      *uuid.UUID
	ServiceName *string
	From        *MonthYear
	To          *MonthYear
}
