package standarddata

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

type sdResp struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func sdCall(t *testing.T, h http.Handler, path string, data any) sdResp {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"action": "call", "data": data, "meta": map[string]any{"page": 1, "pageSize": 10}})
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out sdResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return out
}

func TestStandardDataCRUDContract(t *testing.T) {
	testutil.NewTestDB(t, &StandardData{})
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)

	create := sdCall(t, r, "/api/v1/standard-data/create", map[string]any{"Name": "套餐A", "Code": "P1"})
	if create.Code != 0 {
		t.Fatalf("create 失败: %+v", create)
	}
	var row StandardData
	if err := json.Unmarshal(create.Data, &row); err != nil {
		t.Fatalf("unmarshal create: %v", err)
	}
	if row.ID == 0 || row.Name != "套餐A" || row.Code != "P1" {
		t.Fatalf("create 返回不正确: %+v", row)
	}

	list := sdCall(t, r, "/api/v1/standard-data/list", map[string]any{})
	if list.Code != 0 {
		t.Fatalf("list 失败: %+v", list)
	}
	var page struct {
		List []StandardData `json:"list"`
	}
	if err := json.Unmarshal(list.Data, &page); err != nil || len(page.List) != 1 {
		t.Fatalf("list 数据不正确: %+v err=%v", page, err)
	}

	toggle := sdCall(t, r, "/api/v1/standard-data/status", map[string]any{"id": row.ID, "status": true})
	if toggle.Code != 0 {
		t.Fatalf("status 失败: %+v", toggle)
	}
	var toggled StandardData
	if err := json.Unmarshal(toggle.Data, &toggled); err != nil || !toggled.Enabled {
		t.Fatalf("status 返回不正确: %+v err=%v", toggled, err)
	}

	missing := sdCall(t, r, "/api/v1/standard-data/status", map[string]any{"id": 999999, "status": true})
	if missing.Code != 40400 || missing.Message != "记录不存在" {
		t.Fatalf("缺失记录应返回 40400: %+v", missing)
	}
}
