package apilog

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/resp"
	"chaos-go/internal/framework/web"
)

type midEnvelope struct {
	Code      int    `json:"code"`
	RequestID string `json:"requestId"`
}

func TestMiddlewareRecordsRequestID(t *testing.T) {
	// 清空通道中可能残留的记录
	for {
		select {
		case <-logCh:
		default:
			goto drained
		}
	}
drained:

	r := web.NewRouter()
	r.Use(Middleware())
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	g.POST("/demo/get", func(c *web.Context) {
		resp.Success(c, map[string]any{"ok": true})
	})

	body := bytes.NewReader([]byte(`{"action":"get","data":{},"meta":{}}`))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/demo/get", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	var out midEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if out.RequestID == "" {
		t.Fatalf("响应缺少 requestId")
	}

	select {
	case logRec := <-logCh:
		if logRec.RequestID != out.RequestID {
			t.Fatalf("apilog requestId = %q, 响应 = %q", logRec.RequestID, out.RequestID)
		}
		if logRec.Path != "/api/v1/demo/get" || logRec.Method != http.MethodPost || logRec.StatusCode != http.StatusOK {
			t.Fatalf("apilog 字段不正确: %+v", logRec)
		}
	case <-time.After(time.Second):
		t.Fatalf("apilog 未记录请求")
	}

	if shouldWarnSlow(1) {
		t.Fatalf("1ms 不应触发慢请求告警")
	}
	if !shouldWarnSlow(60_000) {
		t.Fatalf("60s 应触发慢请求告警")
	}
}

func TestMiddlewareSkipsNonAPIPath(t *testing.T) {
	r := web.NewRouter()
	r.Use(Middleware())
	r.GET("/static/ok", func(c *web.Context) { c.String(http.StatusOK, "ok") })
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/ok", nil))
	if rec.Body.String() != "ok" {
		t.Fatalf("静态路径不应被 apilog 影响")
	}
	if strings.Contains(rec.Body.String(), "requestId") {
		t.Fatalf("静态路径不应写入 requestId")
	}
}
