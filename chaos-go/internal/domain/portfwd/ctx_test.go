package portfwd

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
)

func TestPortfwdRepositoryAndStatusHonorContext(t *testing.T) {
	db := testutil.NewTestDB(t, &PortForwarding{}, &SshConnection{})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := FindAllSshConns(ctx); err == nil {
		t.Fatalf("已取消 ctx 的 FindAllSshConns 应返回错误")
	}
	if _, err := FindPortForwardingByID(ctx, 1); err == nil {
		t.Fatalf("已取消 ctx 的 FindPortForwardingByID 应返回错误")
	}
	if err := SavePortForwarding(ctx, &PortForwarding{Name: "x", Direction: DirectionDirect, Port: 12345, TargetHost: "h", TargetPort: 80, Source: SourceManual}); err == nil {
		t.Fatalf("已取消 ctx 的 SavePortForwarding 应返回错误")
	}

	rule := &PortForwarding{
		Name: "ctx-rule", Direction: DirectionDirect, BindAddress: "127.0.0.1",
		Port: 23456, TargetHost: "127.0.0.1", TargetPort: 1, Source: SourceManual,
	}
	if err := db.Create(rule).Error; err != nil {
		t.Fatal(err)
	}
	got, err := FindPortForwardingByID(context.Background(), rule.ID)
	if err != nil || got.Name != "ctx-rule" {
		t.Fatalf("正常 ctx 查询失败: %+v err=%v", got, err)
	}
	if _, err := SetForwardStatus(ctx, rule.ID, true); err == nil {
		t.Fatalf("SetForwardStatus 使用已取消 ctx 应返回错误")
	}

	// HTTP 侧：请求 ctx 取消后，status toggle 经 SetterCtx 查询失败并返回统一 500 信封
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)
	body := []byte(`{"action":"status","data":{"id":` + jsonInt(rule.ID) + `,"status":true}}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/port-forwards/status", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	var out struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v body=%s", err, rec.Body.String())
	}
	if out.Code != 50000 || out.Message != "服务器内部错误" {
		t.Fatalf("取消的请求 ctx 应返回统一 500: %+v", out)
	}
}

func jsonInt(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
