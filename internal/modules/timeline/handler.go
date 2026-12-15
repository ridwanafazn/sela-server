package timeline

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/ridwanafazn/sela-server/internal/platform/httpx"
	"github.com/ridwanafazn/sela-server/internal/shared/apierrors"
	"github.com/ridwanafazn/sela-server/internal/shared/authn"
	"github.com/ridwanafazn/sela-server/internal/shared/response"
)

// Handler serves the timeline endpoints.
type Handler struct {
	service  *Service
	proposer *Proposer
}

// NewHandler creates the timeline handler.
func NewHandler(service *Service, proposer *Proposer) *Handler {
	return &Handler{service: service, proposer: proposer}
}

// List handles GET /life-moments.
func (h *Handler) List(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	moments, err := h.service.List(c.Request.Context(), userID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Data(c, http.StatusOK, moments)
}

// Create handles POST /life-moments.
func (h *Handler) Create(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	var input Input
	if !httpx.BindJSON(c, &input) {
		return
	}
	moment, err := h.service.Create(c.Request.Context(), userID, input)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Data(c, http.StatusCreated, moment)
}

// Update handles PUT /life-moments/{momentId}.
func (h *Handler) Update(c *gin.Context) {
	userID, id, ok := owned(c)
	if !ok {
		return
	}
	var input Input
	if !httpx.BindJSON(c, &input) {
		return
	}
	moment, err := h.service.Update(c.Request.Context(), userID, id, input)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Data(c, http.StatusOK, moment)
}

// Delete handles DELETE /life-moments/{momentId}.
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

// Proposals handles GET /life-moment-proposals.
func (h *Handler) Proposals(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	overview, err := h.proposer.Overview(c.Request.Context(), userID)
	respond(c, overview, err)
}

// Refresh handles POST /life-moment-proposals/refresh.
func (h *Handler) Refresh(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	overview, err := h.proposer.Refresh(c.Request.Context(), userID)
	respond(c, overview, err)
}

// SetSources handles PUT /life-moment-proposals/sources.
func (h *Handler) SetSources(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	var choices Choices
	if !httpx.BindJSON(c, &choices) {
		return
	}
	overview, err := h.proposer.SetSources(c.Request.Context(), userID, choices)
	respond(c, overview, err)
}

func respond(c *gin.Context, overview Overview, err error) {
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Data(c, http.StatusOK, overview)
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
	id := c.Param("momentId")
	if _, err := uuid.Parse(id); err != nil {
		response.Error(c, notFound())
		return "", "", false
	}
	return userID, id, true
}
