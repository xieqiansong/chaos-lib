package project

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

type prResp struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func prCall(t *testing.T, h http.Handler, path string, data any) prResp {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"action": "call", "data": data, "meta": map[string]any{"page": 1, "pageSize": 10}})
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out prResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", path, rec.Body.String())
	}
	return out
}

func TestProjectHTTPContract(t *testing.T) {
	testutil.NewTestDB(t, &ProjectGroup{}, &Project{})
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)

	if out := prCall(t, r, "/api/v1/project-groups/list", map[string]any{}); out.Code != 0 {
		t.Fatalf("project-groups/list 失败: %+v", out)
	}

	projects := prCall(t, r, "/api/v1/projects/list", map[string]any{})
	if projects.Code != 0 {
		t.Fatalf("projects/list 失败: %+v", projects)
	}
	var page struct {
		List []ProjectListItem `json:"list"`
	}
	if err := json.Unmarshal(projects.Data, &page); err != nil || len(page.List) != 0 {
		t.Fatalf("projects/list 空数据不正确: %+v err=%v", page, err)
	}

	badGroup := prCall(t, r, "/api/v1/projects/list?groupId=abc", map[string]any{})
	if badGroup.Code != 40001 || badGroup.Message != "无效的groupId" {
		t.Fatalf("无效 groupId 应返回 40001: %+v", badGroup)
	}
}
