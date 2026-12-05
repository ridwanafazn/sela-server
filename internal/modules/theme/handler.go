package theme

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/ridwanafazn/sela-server/internal/platform/httpx"
	"github.com/ridwanafazn/sela-server/internal/shared/apierrors"
	"github.com/ridwanafazn/sela-server/internal/shared/authn"
	"github.com/ridwanafazn/sela-server/internal/shared/response"
)

// Handler serves the theme endpoints.
type Handler struct {
	service *Service
}

// NewHandler creates the theme handler.
func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

type nameRequest struct {
	Name string `json:"name"`
}

type mergeRequest struct {
	IntoThemeID string `json:"into_theme_id"`
}

// List handles GET /themes.
func (h *Handler) List(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	from, ok := dateQuery(c, "from")
	if !ok {
		return
	}
	to, ok := dateQuery(c, "to")
	if !ok {
		return
	}
	overview, err := h.service.Overview(c.Request.Context(), userID, from, to)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Data(c, http.StatusOK, overview)
}

// Get handles GET /themes/{themeId}.
func (h *Handler) Get(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	themeID, ok := pathID(c, "themeId", "The theme was not found.")
	if !ok {
		return
	}
	detail, err := h.service.Get(c.Request.Context(), userID, themeID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Data(c, http.StatusOK, detail)
}

// Rename handles PATCH /themes/{themeId}.
func (h *Handler) Rename(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	themeID, ok := pathID(c, "themeId", "The theme was not found.")
	if !ok {
		return
	}
	var request nameRequest
	if !httpx.BindJSON(c, &request) {
		return
	}
	ref, err := h.service.Rename(c.Request.Context(), userID, themeID, request.Name)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Data(c, http.StatusOK, ref)
}

// Merge handles POST /themes/{themeId}/merge.
func (h *Handler) Merge(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	themeID, ok := pathID(c, "themeId", "The theme was not found.")
	if !ok {
		return
	}
	var request mergeRequest
	if !httpx.BindJSON(c, &request) {
		return
	}
	if _, err := uuid.Parse(request.IntoThemeID); err != nil {
		response.Error(c, apierrors.NotFound("The theme was not found."))
		return
	}
	ref, err := h.service.Merge(c.Request.Context(), userID, themeID, request.IntoThemeID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Data(c, http.StatusOK, ref)
}

// Delete handles DELETE /themes/{themeId}.
func (h *Handler) Delete(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	themeID, ok := pathID(c, "themeId", "The theme was not found.")
	if !ok {
		return
	}
	if err := h.service.Delete(c.Request.Context(), userID, themeID); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
}

// JournalThemes handles GET /journals/{journalId}/themes.
func (h *Handler) JournalThemes(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	journalID, ok := pathID(c, "journalId", "The journal was not found.")
	if !ok {
		return
	}
	themes, err := h.service.JournalThemes(c.Request.Context(), userID, journalID)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Data(c, http.StatusOK, themes)
}

// Attach handles POST /journals/{journalId}/themes.
func (h *Handler) Attach(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	journalID, ok := pathID(c, "journalId", "The journal was not found.")
	if !ok {
		return
	}
	var request nameRequest
	if !httpx.BindJSON(c, &request) {
		return
	}
	attached, err := h.service.Attach(c.Request.Context(), userID, journalID, request.Name)
	if err != nil {
		response.Error(c, err)
		return
	}
	response.Data(c, http.StatusCreated, attached)
}

// Detach handles DELETE /journals/{journalId}/themes/{themeId}.
func (h *Handler) Detach(c *gin.Context) {
	userID, ok := principal(c)
	if !ok {
		return
	}
	journalID, ok := pathID(c, "journalId", "The journal was not found.")
	if !ok {
		return
	}
	themeID, ok := pathID(c, "themeId", "The theme was not found.")
	if !ok {
		return
	}
	if err := h.service.Detach(c.Request.Context(), userID, journalID, themeID); err != nil {
		response.Error(c, err)
		return
	}
	response.NoContent(c)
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

func dateQuery(c *gin.Context, name string) (*time.Time, bool) {
	value := c.Query(name)
	if value == "" {
		return nil, true
	}
	parsed, err := time.Parse(dateLayout, value)
	if err != nil {
		response.Error(c, apierrors.Validation("The request is invalid.", apierrors.Detail{
			Field:   name,
			Code:    "INVALID_FORMAT",
			Message: "Use the YYYY-MM-DD format.",
		}))
		return nil, false
	}
	return &parsed, true
}
