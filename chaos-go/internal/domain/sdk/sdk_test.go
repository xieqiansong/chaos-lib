package sdk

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

type sdkResp struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func sdkCall(t *testing.T, h http.Handler, path string, data any) sdkResp {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"action": "call", "data": data})
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out sdkResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", path, rec.Body.String())
	}
	return out
}

func TestSdkSourcesHTTPContract(t *testing.T) {
	testutil.NewTestDB(t, &SdkSource{})
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)

	empty := sdkCall(t, r, "/api/v1/sdks/listSources", map[string]any{})
	if empty.Code != 0 {
		t.Fatalf("listSources 失败: %+v", empty)
	}

	created := sdkCall(t, r, "/api/v1/sdks/createSource", map[string]any{
		"Name":    "nodedemo",
		"Sources": []map[string]string{{"Kind": "single", "Root": "/opt/sdks/v1"}},
		"Current": "/opt/sdks/v1",
	})
	if created.Code != 0 {
		t.Fatalf("createSource 失败: %+v", created)
	}
	var src SdkSource
	if err := json.Unmarshal(created.Data, &src); err != nil || src.Name != "nodedemo" {
		t.Fatalf("createSource 返回不正确: %+v err=%v", src, err)
	}

	dup := sdkCall(t, r, "/api/v1/sdks/createSource", map[string]any{
		"Name": "nodedemo", "Sources": []map[string]string{{"Kind": "single", "Root": "/opt/sdks/v1"}},
	})
	if dup.Code != 40900 || !strings.Contains(dup.Message, "already exists") {
		t.Fatalf("重复 Source 应返回 40900: %+v", dup)
	}

	noName := sdkCall(t, r, "/api/v1/sdks/createSource", map[string]any{"Sources": []map[string]string{}})
	if noName.Code != 40001 {
		t.Fatalf("缺 Name 应返回 40001: %+v", noName)
	}

	list := sdkCall(t, r, "/api/v1/sdks/listSources", map[string]any{})
	if list.Code != 0 {
		t.Fatalf("listSources 失败: %+v", list)
	}
	var srcs []SdkSource
	if err := json.Unmarshal(list.Data, &srcs); err != nil || len(srcs) != 1 || srcs[0].Name != "nodedemo" {
		t.Fatalf("listSources 数据不正确: %+v err=%v", srcs, err)
	}
}
