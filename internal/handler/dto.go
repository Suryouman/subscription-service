package handler

import (
	"strings"

	"github.com/google/uuid"

	"subscription-service/internal/domain"
)

// subscriptionRequest is the create/update request body. Raw string fields let
// us return precise, field-level 400 responses.
type subscriptionRequest struct {
	ServiceName string  `json:"service_name"`
	Price       *int    `json:"price"`
	UserID      string  `json:"user_id"`
	StartDate   string  `json:"start_date"`
	EndDate     *string `json:"end_date"`
}

// toDomain converts the request into a domain entity, collecting all field errors.
func (r subscriptionRequest) toDomain() (domain.Subscription, map[string]string) {
	problems := map[string]string{}
	sub := domain.Subscription{ServiceName: strings.TrimSpace(r.ServiceName)}

	if sub.ServiceName == "" {
		problems["service_name"] = "is required"
	}

	switch {
	case r.Price == nil:
		problems["price"] = "is required"
	case *r.Price < 0:
		problems["price"] = "must be a non-negative integer"
	default:
		sub.Price = *r.Price
	}

	switch id, err := uuid.Parse(strings.TrimSpace(r.UserID)); {
	case strings.TrimSpace(r.UserID) == "":
		problems["user_id"] = "is required"
	case err != nil:
		problems["user_id"] = "must be a valid UUID"
	default:
		sub.UserID = id
	}

	if strings.TrimSpace(r.StartDate) == "" {
		problems["start_date"] = "is required"
	} else if start, err := domain.ParseMonthYear(r.StartDate); err != nil {
		problems["start_date"] = "must be in MM-YYYY format"
	} else {
		sub.StartDate = start
	}

	if r.EndDate != nil && strings.TrimSpace(*r.EndDate) != "" {
		if end, err := domain.ParseMonthYear(*r.EndDate); err != nil {
			problems["end_date"] = "must be in MM-YYYY format"
		} else {
			sub.EndDate = &end
		}
	}

	if _, badStart := problems["start_date"]; !badStart {
		if _, badEnd := problems["end_date"]; !badEnd {
			if sub.EndDate != nil && sub.EndDate.Before(sub.StartDate.Time) {
				problems["end_date"] = "must be on or after start_date"
			}
		}
	}

	return sub, problems
}

// subscriptionResponse is the API representation of a subscription.
type subscriptionResponse struct {
	ID          int64   `json:"id"`
	ServiceName string  `json:"service_name"`
	Price       int     `json:"price"`
	UserID      string  `json:"user_id"`
	StartDate   string  `json:"start_date"`
	EndDate     *string `json:"end_date,omitempty"`
}

func newSubscriptionResponse(s domain.Subscription) subscriptionResponse {
	resp := subscriptionResponse{
		ID:          s.ID,
		ServiceName: s.ServiceName,
		Price:       s.Price,
		UserID:      s.UserID.String(),
		StartDate:   s.StartDate.String(),
	}
	if s.EndDate != nil && !s.EndDate.IsZero() {
		end := s.EndDate.String()
		resp.EndDate = &end
	}
	return resp
}

// listResponse wraps a page of subscriptions.
type listResponse struct {
	Items  []subscriptionResponse `json:"items"`
	Limit  int                    `json:"limit"`
	Offset int                    `json:"offset"`
	Count  int                    `json:"count"`
}

// costResponse is the aggregation result, echoing the applied filters.
type costResponse struct {
	TotalPrice  int64   `json:"total_price"`
	Currency    string  `json:"currency"`
	From        *string `json:"from,omitempty"`
	To          *string `json:"to,omitempty"`
	UserID      *string `json:"user_id,omitempty"`
	ServiceName *string `json:"service_name,omitempty"`
}
