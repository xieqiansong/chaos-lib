package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"chaos-go/internal/framework/web"
)

type envelopeResp struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"requestId"`
}

func TestRecoverWritesUnifiedEnvelope(t *testing.T) {
	r := web.NewRouter()
	r.Use(Recover())
	r.GET("/boom", func(c *web.Context) { panic("boom") })

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/boom", nil))

	var got envelopeResp
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("响应不是合法 JSON: %v, body=%s", err, rec.Body.String())
	}
	if got.Code != 50000 || got.Message != "服务器内部错误" {
		t.Fatalf("unexpected envelope: %+v", got)
	}
	if got.RequestID == "" {
		t.Fatalf("响应缺少 requestId")
	}
}

func TestRecoverDoesNotRewriteWrittenResponse(t *testing.T) {
	r := web.NewRouter()
	r.Use(Recover())
	r.GET("/partial", func(c *web.Context) {
		c.String(http.StatusOK, "partial")
		panic("late boom")
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/partial", nil))
	if rec.Body.String() != "partial" {
		t.Fatalf("已写出响应不应被覆盖，got %q", rec.Body.String())
	}
}
