package domain_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"subscription-service/internal/domain"
)

func TestMonthYear_JSONRoundTrip(t *testing.T) {
	var my domain.MonthYear
	if err := json.Unmarshal([]byte(`"07-2025"`), &my); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if my.Year() != 2025 || my.Month() != 7 || my.Day() != 1 {
		t.Fatalf("unexpected date: %v", my.Time)
	}

	out, err := json.Marshal(my)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(out) != `"07-2025"` {
		t.Fatalf("got %s, want \"07-2025\"", out)
	}
}

func TestParseMonthYear_Invalid(t *testing.T) {
	for _, s := range []string{"2025-07", "13-2025", "julesy", ""} {
		if _, err := domain.ParseMonthYear(s); err == nil {
			t.Errorf("expected error for %q", s)
		}
	}
}

func TestSubscription_Validate(t *testing.T) {
	start := mustMonth(t, "07-2025")

	valid := domain.Subscription{
		ServiceName: "Yandex Plus",
		Price:       400,
		UserID:      uuid.New(),
		StartDate:   start,
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid, got %v", err)
	}

	end := mustMonth(t, "06-2025")
	badPeriod := valid
	badPeriod.EndDate = &end
	if err := badPeriod.Validate(); err == nil {
		t.Error("expected error when end_date is before start_date")
	}

	if err := (domain.Subscription{}).Validate(); err == nil {
		t.Error("expected error for empty subscription")
	}
}

func mustMonth(t *testing.T, s string) domain.MonthYear {
	t.Helper()
	m, err := domain.ParseMonthYear(s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return m
}
