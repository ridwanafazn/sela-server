package httpx

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestAccessLogDoesNotContainRequestContent guards the privacy rule that HTTP
// access logs contain metadata only. Query strings and JSON bodies are user
// content and must never reach the log stream.
func TestAccessLogDoesNotContainRequestContent(t *testing.T) {
	gin.SetMode(gin.TestMode)

	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))

	router := gin.New()
	router.Use(RequestID(), AccessLog(log))
	router.POST("/api/v1/echo", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})

	request := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/echo?query=SECRET_QUERY_MARKER",
		strings.NewReader(`{"content":"SECRET_BODY_MARKER"}`),
	)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	output := logs.String()
	if strings.Contains(output, "SECRET_QUERY_MARKER") {
		t.Fatalf("access log contains query string: %s", output)
	}
	if strings.Contains(output, "SECRET_BODY_MARKER") {
		t.Fatalf("access log contains request body: %s", output)
	}
	if !strings.Contains(output, `"msg":"http request"`) {
		t.Fatalf("access log is missing the request event: %s", output)
	}
	if !strings.Contains(output, `"route":"/api/v1/echo"`) {
		t.Fatalf("access log is missing the route: %s", output)
	}
}
