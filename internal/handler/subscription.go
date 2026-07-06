package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"subscription-service/internal/domain"
)

const maxBodyBytes = 1 << 20 // 1 MiB

// SubscriptionHandler exposes HTTP handlers for subscription operations.
type SubscriptionHandler struct {
	service Service
}

// NewSubscriptionHandler constructs the handler.
func NewSubscriptionHandler(service Service) *SubscriptionHandler {
	return &SubscriptionHandler{service: service}
}

// Create handles POST /api/v1/subscriptions.
func (h *SubscriptionHandler) Create(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeJSON[subscriptionRequest](w, r)
	if !ok {
		return
	}
	sub, problems := req.toDomain()
	if len(problems) > 0 {
		writeError(w, http.StatusBadRequest, "invalid request body", problems)
		return
	}
	created, err := h.service.Create(r.Context(), sub)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, newSubscriptionResponse(*created))
}

// GetByID handles GET /api/v1/subscriptions/{id}.
func (h *SubscriptionHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	sub, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newSubscriptionResponse(*sub))
}

// List handles GET /api/v1/subscriptions.
func (h *SubscriptionHandler) List(w http.ResponseWriter, r *http.Request) {
	filter, ok := parseListFilter(w, r)
	if !ok {
		return
	}
	items, err := h.service.List(r.Context(), filter)
	if err != nil {
		h.handleError(w, err)
		return
	}
	resp := listResponse{
		Items:  make([]subscriptionResponse, 0, len(items)),
		Limit:  filter.Limit,
		Offset: filter.Offset,
		Count:  len(items),
	}
	for _, s := range items {
		resp.Items = append(resp.Items, newSubscriptionResponse(s))
	}
	writeJSON(w, http.StatusOK, resp)
}

// Update handles PUT /api/v1/subscriptions/{id}.
func (h *SubscriptionHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	req, ok := decodeJSON[subscriptionRequest](w, r)
	if !ok {
		return
	}
	sub, problems := req.toDomain()
	if len(problems) > 0 {
		writeError(w, http.StatusBadRequest, "invalid request body", problems)
		return
	}
	updated, err := h.service.Update(r.Context(), id, sub)
	if err != nil {
		h.handleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newSubscriptionResponse(*updated))
}

// Delete handles DELETE /api/v1/subscriptions/{id}.
func (h *SubscriptionHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(w, r)
	if !ok {
		return
	}
	if err := h.service.Delete(r.Context(), id); err != nil {
		h.handleError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// CalculateCost handles GET /api/v1/subscriptions/cost.
func (h *SubscriptionHandler) CalculateCost(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	problems := map[string]string{}
	var filter domain.CostFilter

	if v := strings.TrimSpace(q.Get("user_id")); v != "" {
		if id, err := uuid.Parse(v); err != nil {
			problems["user_id"] = "must be a valid UUID"
		} else {
			filter.UserID = &id
		}
	}
	if v := strings.TrimSpace(q.Get("service_name")); v != "" {
		filter.ServiceName = &v
	}
	if v := strings.TrimSpace(q.Get("from")); v != "" {
		if from, err := domain.ParseMonthYear(v); err != nil {
			problems["from"] = "must be in MM-YYYY format"
		} else {
			filter.From = &from
		}
	}
	if v := strings.TrimSpace(q.Get("to")); v != "" {
		if to, err := domain.ParseMonthYear(v); err != nil {
			problems["to"] = "must be in MM-YYYY format"
		} else {
			filter.To = &to
		}
	}
	if len(problems) > 0 {
		writeError(w, http.StatusBadRequest, "invalid query parameters", problems)
		return
	}

	total, err := h.service.CalculateCost(r.Context(), filter)
	if err != nil {
		h.handleError(w, err)
		return
	}

	resp := costResponse{TotalPrice: total, Currency: "RUB", ServiceName: filter.ServiceName}
	if filter.From != nil {
		s := filter.From.String()
		resp.From = &s
	}
	if filter.To != nil {
		s := filter.To.String()
		resp.To = &s
	}
	if filter.UserID != nil {
		s := filter.UserID.String()
		resp.UserID = &s
	}
	writeJSON(w, http.StatusOK, resp)
}

// --- request parsing helpers ---

func parseListFilter(w http.ResponseWriter, r *http.Request) (domain.ListFilter, bool) {
	q := r.URL.Query()
	problems := map[string]string{}
	filter := domain.ListFilter{Limit: 50, Offset: 0}

	if v := strings.TrimSpace(q.Get("user_id")); v != "" {
		if id, err := uuid.Parse(v); err != nil {
			problems["user_id"] = "must be a valid UUID"
		} else {
			filter.UserID = &id
		}
	}
	if v := strings.TrimSpace(q.Get("service_name")); v != "" {
		filter.ServiceName = &v
	}
	if v := strings.TrimSpace(q.Get("limit")); v != "" {
		if n, err := strconv.Atoi(v); err != nil || n < 1 || n > 100 {
			problems["limit"] = "must be an integer between 1 and 100"
		} else {
			filter.Limit = n
		}
	}
	if v := strings.TrimSpace(q.Get("offset")); v != "" {
		if n, err := strconv.Atoi(v); err != nil || n < 0 {
			problems["offset"] = "must be a non-negative integer"
		} else {
			filter.Offset = n
		}
	}
	if len(problems) > 0 {
		writeError(w, http.StatusBadRequest, "invalid query parameters", problems)
		return domain.ListFilter{}, false
	}
	return filter, true
}

func parseID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid subscription id",
			map[string]string{"id": "must be a positive integer"})
		return 0, false
	}
	return id, true
}

// decodeJSON decodes the request body into T, writing a 400 response on failure.
func decodeJSON[T any](w http.ResponseWriter, r *http.Request) (T, bool) {
	var v T
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
		msg := "request body must be valid JSON"
		if errors.Is(err, io.EOF) {
			msg = "request body must not be empty"
		}
		writeError(w, http.StatusBadRequest, msg, map[string]string{"body": err.Error()})
		return v, false
	}
	return v, true
}

// handleError maps domain errors to HTTP status codes.
func (h *SubscriptionHandler) handleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		writeError(w, http.StatusNotFound, "subscription not found", nil)
	case errors.Is(err, domain.ErrValidation):
		writeError(w, http.StatusBadRequest, err.Error(), nil)
	default:
		writeError(w, http.StatusInternalServerError, "internal server error", nil)
	}
}
