package httpx

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ridwanafazn/sela-server/internal/platform/observability"
)

// Metrics records request count, status class, and latency by route. It never
// records query strings, bodies, user IDs, or journal content.
func Metrics(registry *observability.Registry) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		status := c.Writer.Status()
		class := strconv.Itoa(status/100) + "xx"
		classRoute := routeClass(route)
		labels := observability.Labels{
			"route":        route,
			"route_class":  classRoute,
			"method":       c.Request.Method,
			"status":       strconv.Itoa(status),
			"status_class": class,
		}
		registry.IncCounter("http_requests_total", labels, 1)
		registry.ObserveHistogram(
			"http_request_duration_seconds",
			observability.Labels{"route": route, "route_class": classRoute, "method": c.Request.Method},
			time.Since(start).Seconds(),
			observability.HTTPDurationBuckets,
		)
	}
}

func routeClass(route string) string {
	if strings.Contains(route, "/messages") ||
		strings.Contains(route, "/insights") ||
		strings.Contains(route, "/analysis") {
		return "ai"
	}
	return "api"
}

// MetricsHandler serves the Prometheus text exposition endpoint.
func MetricsHandler(registry *observability.Registry, token string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !authorizedMetrics(c, token) {
			c.String(http.StatusUnauthorized, "unauthorized")
			return
		}
		c.Header("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		c.String(http.StatusOK, registry.Render())
	}
}

// AlertsHandler serves the in-process staging alert evaluation.
func AlertsHandler(registry *observability.Registry, token string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !authorizedMetrics(c, token) {
			c.String(http.StatusUnauthorized, "unauthorized")
			return
		}
		c.JSON(http.StatusOK, gin.H{"alerts": observability.Evaluate(registry)})
	}
}

func authorizedMetrics(c *gin.Context, token string) bool {
	if strings.TrimSpace(token) == "" {
		return true
	}
	header := strings.TrimSpace(c.GetHeader("Authorization"))
	return header == "Bearer "+token
}
