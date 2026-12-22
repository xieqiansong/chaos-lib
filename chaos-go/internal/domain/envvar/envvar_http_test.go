package envvar

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/web"
)

type evResp struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func evCall(t *testing.T, h http.Handler, path string, data any) evResp {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"action": "call", "data": data})
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out evResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", path, rec.Body.String())
	}
	return out
}

func TestEnvvarHTTPValidationContract(t *testing.T) {
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)

	// 空 patch 请求应被拒绝，且不触碰系统环境
	empty := evCall(t, r, "/api/v1/env-variables/patch", map[string]any{})
	if empty.Code != 40001 || empty.Message != "请求体不能为空（至少需要 system 或 user 之一）" {
		t.Fatalf("空 patch 应返回 40001: %+v", empty)
	}
}
