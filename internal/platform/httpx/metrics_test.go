package httpx_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/ridwanafazn/sela-server/internal/platform/httpx"
	"github.com/ridwanafazn/sela-server/internal/platform/observability"
)

func newMetricsRouter(registry *observability.Registry, token string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	return httpx.NewRouter(httpx.RouterOptions{
		Env:          "test",
		MaxBodyBytes: 1024,
		Metrics:      registry,
		MetricsToken: token,
		Register: func(api *gin.RouterGroup) {
			api.GET("/boom", func(c *gin.Context) {
				c.Status(http.StatusInternalServerError)
			})
		},
	})
}

func TestMetricsEndpointAndHTTPMetrics(t *testing.T) {
	registry := observability.NewRegistry()
	router := newMetricsRouter(registry, "")

	for _, path := range []string{"/api/v1/health/live", "/api/v1/health/live", "/api/v1/does-not-exist", "/api/v1/boom"} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("metrics status = %d", recorder.Code)
	}
	body := recorder.Body.String()
	for _, want := range []string{
		"http_requests_total",
		`route="/api/v1/health/live"`,
		`status_class="5xx"`,
		`route="unmatched"`,
		"http_request_duration_seconds_bucket",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics body is missing %q:\n%s", want, body)
		}
	}
}

func TestMetricsToken(t *testing.T) {
	router := newMetricsRouter(observability.NewRegistry(), "secret")

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", recorder.Code)
	}

	request := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	request.Header.Set("Authorization", "Bearer secret")
	recorder = httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("authorized status = %d, want 200", recorder.Code)
	}
}

func TestAlertsEndpoint(t *testing.T) {
	registry := observability.NewRegistry()
	for index := 0; index < 20; index++ {
		registry.IncCounter("http_requests_total", observability.Labels{"status_class": "5xx"}, 1)
	}
	router := newMetricsRouter(registry, "")

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/metrics/alerts", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("alerts status = %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "SelaHighHTTPErrorRate") {
		t.Errorf("alerts body = %s", recorder.Body.String())
	}
}
