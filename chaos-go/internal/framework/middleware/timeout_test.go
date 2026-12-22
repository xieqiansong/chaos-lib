package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"chaos-go/internal/framework/web"
)

func TestTimeoutSetsDeadline(t *testing.T) {
	r := web.NewRouter()
	g := r.Group("/api")
	g.Use(Timeout(5 * time.Second))
	hasDeadline := false
	g.GET("/ok", func(c *web.Context) {
		_, hasDeadline = c.Request.Context().Deadline()
		c.Status(http.StatusOK)
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/ok", nil))
	if !hasDeadline {
		t.Fatalf("请求上下文应带超时截止时间")
	}
}

func TestTimeoutDisabled(t *testing.T) {
	r := web.NewRouter()
	g := r.Group("/api")
	g.Use(Timeout(0))
	hasDeadline := true
	g.GET("/ok", func(c *web.Context) {
		_, hasDeadline = c.Request.Context().Deadline()
		c.Status(http.StatusOK)
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/ok", nil))
	if hasDeadline {
		t.Fatalf("超时为 0 时不应设置截止时间")
	}
}
