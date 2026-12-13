package step

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/ridwanafazn/sela-server/internal/platform/httpx"
	"github.com/ridwanafazn/sela-server/internal/shared/apierrors"
	"github.com/ridwanafazn/sela-server/internal/shared/authn"
	"github.com/ridwanafazn/sela-server/internal/shared/response"
)

// Handler serves the step endpoints.
type Handler struct {
	service *Service
}

// NewHandler creates the step handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

type createRequest struct {
	Text      string  `json:"text"`
	InsightID *string `json:"insight_id" binding:"omitempty,uuid"`
}

type updateRequest struct {
	Status *string `json:"status"`
	Note   *string `json:"note"`
	Later  bool    `json:"later"`
}

// List handles GET /steps.
func (h *Handler) List(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	views, err := h.service.List(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Data(c, http.StatusOK, views)
}

// Create handles POST /steps.
func (h *Handler) Create(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	var request createRequest
	if !httpx.BindJSON(c, &request) {
		return
	}
	view, created, err := h.service.Create(c.Request.Context(), userID, request.Text, request.InsightID)
	if err != nil {
		response.Error(c, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	response.Data(c, status, view)
}

// Update handles PATCH /steps/{stepId}.
func (h *Handler) Update(c *gin.Context) {
	userID, id, ok := owned(c)
	if !ok {
		return
	}
	var request updateRequest
	if !httpx.BindJSON(c, &request) {
		return
	}
	view, err := h.service.Update(c.Request.Context(), userID, id, Update{
		Status: request.Status, Note: request.Note, Later: request.Later,
	})
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Data(c, http.StatusOK, view)
}

// Delete handles DELETE /steps/{stepId}.
func (h *Handler) Delete(c *gin.Context) {
	userID, id, ok := owned(c)
	if !ok {
		return
	}
	if err := h.service.Delete(c.Request.Context(), userID, id); err != nil {
		response.Error(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func principal(c *gin.Context) (string, bool) {
	c.Header("Cache-Control", "no-store")
	who, ok := authn.From(c.Request.Context())
	if !ok {
		response.Error(c, apierrors.Unauthenticated("Authentication is required."))
		return "", false
	}
	return who.UserID, true
}

func owned(c *gin.Context) (string, string, bool) {
	userID, ok := principal(c)
	if !ok {
		return "", "", false
	}
	id := c.Param("stepId")
	if _, err := uuid.Parse(id); err != nil {
		response.Error(c, notFound())
		return "", "", false
	}
	return userID, id, true
}
