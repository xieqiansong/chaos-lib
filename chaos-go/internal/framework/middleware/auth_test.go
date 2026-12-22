package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"chaos-go/internal/framework/web"
)

func TestAuthMiddleware(t *testing.T) {
	t.Setenv("CHAOS_API_TOKEN", "secret")
	t.Setenv("CHAOS_API_DENY_ACTIONS", "")

	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(AuthMiddleware())
	g.POST("/demo/get", func(c *web.Context) {
		c.JSON(http.StatusOK, map[string]int{"code": 0})
	})

	// 未带 token → 40100
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/demo/get", nil))
	var unauth map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &unauth)
	if int(unauth["code"].(float64)) != 40100 {
		t.Fatalf("缺少 token 应返回 40100，得到 %v", unauth["code"])
	}

	// 错误 token → 40100
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/demo/get", nil)
	req.Header.Set("Authorization", "Bearer wrong")
	r.ServeHTTP(rec, req)
	_ = json.Unmarshal(rec.Body.Bytes(), &unauth)
	if int(unauth["code"].(float64)) != 40100 {
		t.Fatalf("错误 token 应返回 40100")
	}

	// 正确 token → 放行
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/demo/get", nil)
	req.Header.Set("X-Access-Token", "secret")
	r.ServeHTTP(rec, req)
	var ok map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &ok)
	if int(ok["code"].(float64)) != 0 {
		t.Fatalf("正确 token 应放行，得到 %v", rec.Body.String())
	}

	// deny action → 40300
	t.Setenv("CHAOS_API_DENY_ACTIONS", "get")
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/demo/get", nil)
	req.Header.Set("X-Access-Token", "secret")
	r.ServeHTTP(rec, req)
	var denied map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &denied)
	if int(denied["code"].(float64)) != 40300 {
		t.Fatalf("被禁 action 应返回 40300，得到 %v", rec.Body.String())
	}
}

func TestAuthMiddlewareDisabledWithoutToken(t *testing.T) {
	t.Setenv("CHAOS_API_TOKEN", "")
	t.Setenv("CHAOS_API_DENY_ACTIONS", "")

	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(AuthMiddleware())
	ran := false
	g.POST("/demo/get", func(c *web.Context) {
		ran = true
		c.JSON(http.StatusOK, map[string]int{"code": 0})
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/demo/get", nil))
	if !ran {
		t.Fatalf("未配置 token 时应放行请求（启动时输出告警），得到 %s", rec.Body.String())
	}
}
