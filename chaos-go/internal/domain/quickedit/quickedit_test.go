package quickedit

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

type qeResp struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func qeCall(t *testing.T, h http.Handler, path string, data any) qeResp {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"action": "call", "data": data})
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out qeResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", path, rec.Body.String())
	}
	return out
}

func TestQuickEditHTTPContract(t *testing.T) {
	testutil.NewTestDB(t, &QuickEditFile{}, &QuickEditSnapshot{})
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)

	list := qeCall(t, r, "/api/v1/quick-edits/list", map[string]any{})
	if list.Code != 0 {
		t.Fatalf("quick-edits/list 失败: %+v", list)
	}

	missing := qeCall(t, r, "/api/v1/quick-edits/getContent", map[string]any{"id": 999999})
	if missing.Code != 40400 || missing.Message != "文件不存在" {
		t.Fatalf("不存在文件应返回 40400: %+v", missing)
	}

	if out := qeCall(t, r, "/api/v1/quick-edits/delete", map[string]any{}); out.Code != 40001 {
		t.Fatalf("删除缺 id 应返回 40001: %+v", out)
	}
}
