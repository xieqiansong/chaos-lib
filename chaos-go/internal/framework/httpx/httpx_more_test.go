package httpx_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/httpx"
	"chaos-go/internal/framework/web"
)

type apiResp struct {
	Code      int             `json:"code"`
	Message   string          `json:"message"`
	Data      json.RawMessage `json:"data"`
	RequestID string          `json:"requestId"`
	Timestamp int64           `json:"timestamp"`
}

func doJSON(t *testing.T, h http.Handler, method, path, body string, headers map[string]string) (*httptest.ResponseRecorder, apiResp) {
	t.Helper()
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	var req *http.Request
	if reader != nil {
		req = httptest.NewRequest(method, path, reader)
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out apiResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response: %v body=%s", err, rec.Body.String())
	}
	return rec, out
}

func TestParseIDAndParseParam(t *testing.T) {
	r := web.NewRouter()
	r.GET("/items/:id", func(c *web.Context) {
		id, ok := httpx.ParseID(c)
		if !ok {
			return
		}
		c.JSON(http.StatusOK, map[string]any{"id": id, "ok": ok})
	})
	r.GET("/custom/:code", func(c *web.Context) {
		id, ok := httpx.ParseParam(c, "code")
		if !ok {
			return
		}
		c.JSON(http.StatusOK, map[string]any{"id": id, "ok": ok})
	})
	r.GET("/missing", func(c *web.Context) {
		id, ok := httpx.ParseParam(c, "nope")
		if !ok {
			return
		}
		c.JSON(http.StatusOK, map[string]any{"id": id, "ok": ok})
	})

	t.Run("valid id", func(t *testing.T) {
		rec, _ := doJSON(t, r, http.MethodGet, "/items/42", "", nil)
		var data struct {
			ID int  `json:"id"`
			OK bool `json:"ok"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &data); err != nil || data.ID != 42 || !data.OK {
			t.Fatalf("data = %+v err=%v body=%s", data, err, rec.Body.String())
		}
	})

	t.Run("invalid id", func(t *testing.T) {
		rec, got := doJSON(t, r, http.MethodGet, "/items/abc", "", nil)
		if rec.Code != http.StatusOK || got.Code != 40001 || got.Message != "无效的ID" {
			t.Fatalf("无效 id 响应不正确: http=%d resp=%+v", rec.Code, got)
		}
		if got.RequestID == "" || got.Timestamp == 0 {
			t.Fatalf("错误信封应带 requestId/timestamp: %+v", got)
		}
	})

	t.Run("custom param valid", func(t *testing.T) {
		rec, _ := doJSON(t, r, http.MethodGet, "/custom/7", "", nil)
		var data struct {
			ID int `json:"id"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &data); err != nil || data.ID != 7 {
			t.Fatalf("data = %+v err=%v body=%s", data, err, rec.Body.String())
		}
	})

	t.Run("custom param invalid", func(t *testing.T) {
		_, got := doJSON(t, r, http.MethodGet, "/custom/xx", "", nil)
		if got.Code != 40001 || got.Message != "无效的ID" {
			t.Fatalf("无效自定义参数响应不正确: %+v", got)
		}
	})

	t.Run("missing param", func(t *testing.T) {
		_, got := doJSON(t, r, http.MethodGet, "/missing", "", nil)
		if got.Code != 40001 || got.Message != "无效的ID" {
			t.Fatalf("缺失参数响应不正确: %+v", got)
		}
	})
}

func TestInternalAndUpstreamError(t *testing.T) {
	r := web.NewRouter()
	g := r.Group("/api")
	g.Use(envelope.Middleware())
	g.POST("/internal", func(c *web.Context) {
		httpx.InternalError(c, errors.New("secret internal detail"))
	})
	g.POST("/upstream", func(c *web.Context) {
		httpx.UpstreamError(c, errors.New("secret upstream detail"))
	})
	r.GET("/gen", func(c *web.Context) {
		httpx.InternalError(c, errors.New("secret generated detail"))
	})

	t.Run("internal hides detail", func(t *testing.T) {
		rec, got := doJSON(t, r, http.MethodPost, "/api/internal",
			`{"requestId":"req-1","data":{}}`, map[string]string{"Content-Type": "application/json"})
		if rec.Code != http.StatusOK || got.Code != 50000 || got.Message != "服务器内部错误" || got.RequestID != "req-1" {
			t.Fatalf("InternalError 响应不正确: http=%d resp=%+v", rec.Code, got)
		}
		if strings.Contains(rec.Body.String(), "secret internal detail") {
			t.Fatalf("InternalError 不应泄露错误详情: %s", rec.Body.String())
		}
	})

	t.Run("upstream hides detail", func(t *testing.T) {
		rec, got := doJSON(t, r, http.MethodPost, "/api/upstream",
			`{"requestId":"req-2","data":{}}`, map[string]string{"Content-Type": "application/json"})
		if rec.Code != http.StatusOK || got.Code != 50000 || got.Message != "上游服务请求失败" || got.RequestID != "req-2" {
			t.Fatalf("UpstreamError 响应不正确: http=%d resp=%+v", rec.Code, got)
		}
		if strings.Contains(rec.Body.String(), "secret upstream detail") {
			t.Fatalf("UpstreamError 不应泄露错误详情: %s", rec.Body.String())
		}
	})

	t.Run("internal without request id generates one", func(t *testing.T) {
		_, got := doJSON(t, r, http.MethodGet, "/gen", "", nil)
		if got.Code != 50000 || got.Message != "服务器内部错误" {
			t.Fatalf("响应不正确: %+v", got)
		}
		if got.RequestID == "" {
			t.Fatalf("应生成 requestId")
		}
		if strings.Contains(got.Message, "secret") {
			t.Fatalf("不应泄露错误详情: %+v", got)
		}
	})
}

func TestMapErrorAdditionalBranches(t *testing.T) {
	sentinel := errors.New("boom")
	wrapped := fmt.Errorf("wrap: %w", sentinel)
	r := web.NewRouter()
	r.GET("/rule-wrap", func(c *web.Context) {
		httpx.MapError(c, wrapped, []httpx.ErrRule{
			{Status: http.StatusBadRequest, Msg: "nil rule"},
			{Err: sentinel, Status: http.StatusNotFound},
		})
	})
	r.GET("/fallback-502", func(c *web.Context) {
		httpx.MapError(c, errors.New("secret upstream"), nil, http.StatusBadGateway)
	})
	r.GET("/fallback-422", func(c *web.Context) {
		httpx.MapError(c, errors.New("参数类型错误"), []httpx.ErrRule{{Status: http.StatusBadRequest, Msg: "ignored"}}, http.StatusUnprocessableEntity)
	})

	t.Run("wrapped rule with empty msg", func(t *testing.T) {
		_, got := doJSON(t, r, http.MethodGet, "/rule-wrap", "", nil)
		if got.Code != 40400 || got.Message != "wrap: boom" {
			t.Fatalf("规则匹配结果不正确: %+v", got)
		}
	})

	t.Run("explicit 5xx fallback hidden", func(t *testing.T) {
		rec, got := doJSON(t, r, http.MethodGet, "/fallback-502", "", nil)
		if got.Code != 50000 || got.Message != "服务器内部错误" {
			t.Fatalf("5xx fallback 应隐藏详情: %+v", got)
		}
		if strings.Contains(rec.Body.String(), "secret upstream") {
			t.Fatalf("不应泄露详情: %s", rec.Body.String())
		}
	})

	t.Run("4xx fallback keeps message", func(t *testing.T) {
		_, got := doJSON(t, r, http.MethodGet, "/fallback-422", "", nil)
		if got.Code != 40001 || got.Message != "参数类型错误" {
			t.Fatalf("4xx fallback 应保留文案: %+v", got)
		}
	})
}
