package portfwd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
)

type pfEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func newPortfwdRouter() http.Handler {
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)
	return r
}

func pfCall(t *testing.T, h http.Handler, path string, data any, meta map[string]any) pfEnvelope {
	t.Helper()
	if data == nil {
		data = map[string]any{}
	}
	payload := map[string]any{"action": "call", "data": data}
	if meta != nil {
		payload["meta"] = meta
	}
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out pfEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode (%s): %v", rec.Body.String(), err)
	}
	return out
}

func pfCallOK(t *testing.T, h http.Handler, path string, data any, meta map[string]any, dst any) pfEnvelope {
	t.Helper()
	out := pfCall(t, h, path, data, meta)
	if out.Code != 0 {
		t.Fatalf("%s 期望 code=0，得到 %+v", path, out)
	}
	if dst != nil {
		if err := json.Unmarshal(out.Data, dst); err != nil {
			t.Fatalf("%s 解析 data 失败: %v, data=%s", path, err, out.Data)
		}
	}
	return out
}

func TestPortfwdCRUDContractHTTP(t *testing.T) {
	testutil.NewTestDB(t, &SshConnection{}, &PortForwarding{})
	h := newPortfwdRouter()

	// 创建 SSH 连接：响应必须脱敏
	var conn SshConnectionResponse
	out := pfCallOK(t, h, "/api/v1/ssh-conns/create", map[string]any{
		"Name":     "测试SSH",
		"Host":     "10.0.0.5",
		"Port":     22,
		"Username": "root",
		"AuthType": "password",
		"Password": "super-secret-password",
	}, nil, &conn)
	if conn.ID == 0 || !conn.HasPassword || conn.HasPrivateKey {
		t.Fatalf("SSH 创建响应不正确: %+v", conn)
	}
	if strings.Contains(string(out.Data), "super-secret-password") {
		t.Fatalf("SSH 创建响应泄露密码: %s", out.Data)
	}

	// 密码缺失 → 校验失败
	bad := pfCall(t, h, "/api/v1/ssh-conns/create", map[string]any{
		"Name": "无密码", "Host": "10.0.0.5", "Username": "root", "AuthType": "password",
	}, nil)
	if bad.Code != 40001 || !strings.Contains(bad.Message, "密码认证需要提供密码") {
		t.Fatalf("缺少密码应校验失败，得到 %+v", bad)
	}

	// SSH 列表：响应同样脱敏
	var connPage struct {
		List []SshConnectionResponse `json:"list"`
	}
	listOut := pfCallOK(t, h, "/api/v1/ssh-conns/list", map[string]any{}, nil, &connPage)
	if len(connPage.List) != 1 || !connPage.List[0].HasPassword {
		t.Fatalf("SSH 列表不正确: %+v", connPage.List)
	}
	if strings.Contains(string(listOut.Data), "super-secret-password") {
		t.Fatalf("SSH 列表响应泄露密码")
	}

	// SSH 测试接口：不存在的连接 → 40400
	testMissing := pfCall(t, h, "/api/v1/ssh-conns/test", map[string]any{"id": 999999}, nil)
	if testMissing.Code != 40400 || testMissing.Message != "SSH 连接不存在" {
		t.Fatalf("测试不存在连接应返回 40400，得到 %+v", testMissing)
	}

	// 创建直连转发规则（状态强制为 false，来源 manual）
	var rule PortForwardingResponse
	pfCallOK(t, h, "/api/v1/port-forwards/create", map[string]any{
		"Name":        "直连测试",
		"Direction":   "direct",
		"BindAddress": "127.0.0.1",
		"Port":        18081,
		"TargetHost":  "127.0.0.1",
		"TargetPort":  80,
	}, nil, &rule)
	if rule.ID == 0 || rule.Direction != DirectionDirect || rule.Status || rule.Running || rule.Source != SourceManual {
		t.Fatalf("转发创建响应不正确: %+v", rule)
	}

	// 非法方向 → 400
	badRule := pfCall(t, h, "/api/v1/port-forwards/create", map[string]any{
		"Name": "非法方向", "Direction": "bogus", "Port": 18082, "TargetHost": "127.0.0.1", "TargetPort": 80,
	}, nil)
	if badRule.Code != 40001 {
		t.Fatalf("非法方向应返回 40001，得到 %+v", badRule)
	}
	// 非 direct 且无 SSH 连接 → 400
	noConn := pfCall(t, h, "/api/v1/port-forwards/create", map[string]any{
		"Name": "无连接", "Direction": "local", "Port": 18083, "TargetHost": "127.0.0.1", "TargetPort": 80,
	}, nil)
	if noConn.Code != 40001 {
		t.Fatalf("缺少 SSH 连接应返回 40001，得到 %+v", noConn)
	}

	// 列表
	var rulePage struct {
		List []PortForwardingResponse `json:"list"`
	}
	pfCallOK(t, h, "/api/v1/port-forwards/list", map[string]any{}, nil, &rulePage)
	if len(rulePage.List) != 1 || rulePage.List[0].ID != rule.ID {
		t.Fatalf("转发列表不正确: %+v", rulePage.List)
	}
}
