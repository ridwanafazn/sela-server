package tracker

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/ridwanafazn/sela-server/internal/platform/httpx"
	"github.com/ridwanafazn/sela-server/internal/shared/apierrors"
	"github.com/ridwanafazn/sela-server/internal/shared/authn"
	"github.com/ridwanafazn/sela-server/internal/shared/response"
)

// Handler serves the tracker endpoints.
type Handler struct {
	service *Service
}

// NewHandler creates the tracker handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

type createRequest struct {
	ID        *string    `json:"id"`
	Kind      string     `json:"kind"`
	Name      *string    `json:"name"`
	Goal      string     `json:"goal"`
	ShowDays  *bool      `json:"show_days"`
	StartedAt *time.Time `json:"started_at"`
}

type updateRequest struct {
	Name      *string    `json:"name"`
	Goal      *string    `json:"goal"`
	ShowDays  *bool      `json:"show_days"`
	StartedAt *time.Time `json:"started_at"`
	Archived  *bool      `json:"archived"`
}

type eventRequest struct {
	ID         *string    `json:"id"`
	Kind       string     `json:"kind"`
	OccurredAt *time.Time `json:"occurred_at"`
	Note       *string    `json:"note"`
}

// List handles GET /trackers.
func (h *Handler) List(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	archived := c.Query("include_archived") == "true"
	views, err := h.service.List(c.Request.Context(), userID, archived)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Data(c, http.StatusOK, views)
}

// Create handles POST /trackers.
func (h *Handler) Create(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	var request createRequest
	if !httpx.BindJSON(c, &request) {
		return
	}
	view, created, err := h.service.Create(c.Request.Context(), userID, CreateInput{
		ID: request.ID, Kind: request.Kind, Name: request.Name, Goal: request.Goal,
		ShowDays: request.ShowDays, StartedAt: request.StartedAt,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Data(c, createdStatus(created), view)
}

// Get handles GET /trackers/{trackerId}.
func (h *Handler) Get(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	id, ok := pathID(c, "trackerId", "The tracker was not found.")
	if !ok {
		return
	}
	view, err := h.service.Get(c.Request.Context(), userID, id)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Data(c, http.StatusOK, view)
}

// Update handles PATCH /trackers/{trackerId}.
func (h *Handler) Update(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	id, ok := pathID(c, "trackerId", "The tracker was not found.")
	if !ok {
		return
	}
	var request updateRequest
	if !httpx.BindJSON(c, &request) {
		return
	}
	view, err := h.service.Update(c.Request.Context(), userID, id, UpdateInput{
		Name: request.Name, Goal: request.Goal, ShowDays: request.ShowDays,
		StartedAt: request.StartedAt, Archived: request.Archived,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Data(c, http.StatusOK, view)
}

// Delete handles DELETE /trackers/{trackerId}.
func (h *Handler) Delete(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	id, ok := pathID(c, "trackerId", "The tracker was not found.")
	if !ok {
		return
	}
	if err := h.service.Delete(c.Request.Context(), userID, id); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

// Events handles GET /trackers/{trackerId}/events.
func (h *Handler) Events(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	id, ok := pathID(c, "trackerId", "The tracker was not found.")
	if !ok {
		return
	}
	limit, apiErr := parseLimit(c)
	if apiErr != nil {
		response.Error(c, apiErr)
		return
	}
	page, err := h.service.Events(c.Request.Context(), userID, id, c.Query("cursor"), limit)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Collection(c, page.Items, response.Pagination{NextCursor: page.NextCursor, HasMore: page.HasMore})
}

// AddEvent handles POST /trackers/{trackerId}/events.
func (h *Handler) AddEvent(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	id, ok := pathID(c, "trackerId", "The tracker was not found.")
	if !ok {
		return
	}
	var request eventRequest
	if !httpx.BindJSON(c, &request) {
		return
	}
	event, created, err := h.service.AddEvent(c.Request.Context(), userID, id, EventInput{
		ID: request.ID, Kind: request.Kind, OccurredAt: request.OccurredAt, Note: request.Note,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Data(c, createdStatus(created), event)
}

// DeleteEvent handles DELETE /trackers/{trackerId}/events/{eventId}.
func (h *Handler) DeleteEvent(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	trackerID, ok := pathID(c, "trackerId", "The tracker was not found.")
	if !ok {
		return
	}
	eventID, ok := pathID(c, "eventId", "The event was not found.")
	if !ok {
		return
	}
	if err := h.service.DeleteEvent(c.Request.Context(), userID, trackerID, eventID); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

// createdStatus is 201 for a new record and 200 for a retry that found it.
func createdStatus(created bool) int {
	if created {
		return http.StatusCreated
	}
	return http.StatusOK
}

func principal(c *gin.Context) (string, bool) {
	c.Header("Cache-Control", "no-store")
	value, ok := authn.From(c.Request.Context())
	if !ok {
		response.Error(c, apierrors.Unauthenticated("Authentication is required."))
		return "", false
	}
	return value.UserID, true
}

func pathID(c *gin.Context, name, notFound string) (string, bool) {
	value := c.Param(name)
	if _, err := uuid.Parse(value); err != nil {
		response.Error(c, apierrors.NotFound(notFound))
		return "", false
	}
	return value, true
}

func parseLimit(c *gin.Context) (int, *apierrors.Error) {
	raw := strings.TrimSpace(c.Query("limit"))
	if raw == "" {
		return defaultPageSize, nil
	}
	limit, err := strconv.Atoi(raw)
	if err != nil || limit < 1 || limit > maxPageSize {
		return 0, invalid("limit", "INVALID_VALUE", "Limit must be an integer between 1 and 100.")
	}
	return limit, nil
}
