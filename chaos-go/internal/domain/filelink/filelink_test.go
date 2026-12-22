package filelink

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

type flResp struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func flCall(t *testing.T, h http.Handler, path string, data any) flResp {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"action": "call", "data": data, "meta": map[string]any{"page": 1, "pageSize": 10}})
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out flResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", rec.Body.String())
	}
	return out
}

func TestFileLinkHTTPContract(t *testing.T) {
	testutil.NewTestDB(t, &FileLink{})
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)

	if out := flCall(t, r, "/api/v1/file-links/list", map[string]any{}); out.Code != 0 {
		t.Fatalf("list 失败: %+v", out)
	}

	badCreate := flCall(t, r, "/api/v1/file-links/create", map[string]any{"SourcePath": "", "TargetPath": ""})
	if badCreate.Code != 40001 || badCreate.Message != "源路径和目标路径不能为空" {
		t.Fatalf("空路径创建应校验失败: %+v", badCreate)
	}

	statusMissing := flCall(t, r, "/api/v1/file-links/statusOf", map[string]any{"id": 999999})
	if statusMissing.Code != 40400 || statusMissing.Message != "文件连接不存在" {
		t.Fatalf("不存在连接应返回 40400: %+v", statusMissing)
	}
}
