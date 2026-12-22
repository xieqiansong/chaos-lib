package captcha

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
)

type scriptEnvelope struct {
	Code        int             `json:"code"`
	Data        json.RawMessage `json:"data"`
	Description string          `json:"description"`
}

func capCall(t *testing.T, h http.Handler, path string, data any) scriptEnvelope {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"action": "call", "data": data})
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out scriptEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v body=%s", path, err, rec.Body.String())
	}
	return out
}

func TestCaptchaScriptContract(t *testing.T) {
	testutil.NewTestDB(t, &CaptchaRule{})
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	cg := g.Group("/captcha-server")
	cg.POST("/captchaHostQuery", QueryRuleHandler)
	cg.POST("/captchaHostAdd", AddRuleHandler)
	cg.POST("/captchaHostDel", DelRuleHandler)
	cg.POST("/hello", RecognizeHandler)

	// 参数缺失
	missing := capCall(t, r, "/api/v1/captcha-server/captchaHostQuery", map[string]any{"host": "example.com"})
	if missing.Code != CodeHostNoRule {
		t.Fatalf("缺 idcard 应返回 533: %+v", missing)
	}

	// 添加普通规则
	add := capCall(t, r, "/api/v1/captcha-server/captchaHostAdd", map[string]any{
		"host": "example.com", "idcard": "u1", "ocr_type": 1, "img": "#img", "input": "#in",
	})
	if add.Code != CodeHostHasRule {
		t.Fatalf("添加规则应返回 531: %+v", add)
	}

	query := capCall(t, r, "/api/v1/captcha-server/captchaHostQuery", map[string]any{"host": "example.com", "idcard": "u1"})
	if query.Code != CodeHostHasRule {
		t.Fatalf("查询规则应返回 531: %+v", query)
	}
	var rules []CaptchaRule
	if err := json.Unmarshal(query.Data, &rules); err != nil || len(rules) != 1 || rules[0].ImgSelector != "#img" {
		t.Fatalf("规则数据不正确: %+v err=%v", rules, err)
	}

	// 黑名单
	blockAdd := capCall(t, r, "/api/v1/captcha-server/captchaHostAdd", map[string]any{
		"host": "blocked.com", "idcard": "u1", "type": 0,
	})
	if blockAdd.Code != CodeHostHasRule {
		t.Fatalf("添加黑名单应返回 531: %+v", blockAdd)
	}
	blockQuery := capCall(t, r, "/api/v1/captcha-server/captchaHostQuery", map[string]any{"host": "blocked.com", "idcard": "u1"})
	if blockQuery.Code != CodeHostBlacklist {
		t.Fatalf("黑名单查询应返回 530: %+v", blockQuery)
	}

	// 删除
	capCall(t, r, "/api/v1/captcha-server/captchaHostDel", map[string]any{"host": "example.com", "idcard": "u1"})
	after := capCall(t, r, "/api/v1/captcha-server/captchaHostQuery", map[string]any{"host": "example.com", "idcard": "u1"})
	if after.Code != CodeHostNoRule {
		t.Fatalf("删除后查询应返回 533: %+v", after)
	}
}
