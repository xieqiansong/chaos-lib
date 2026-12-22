package crud_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"chaos-go/internal/framework/crud"
	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
)

type lifecycleResp struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func lifecycleCall(t *testing.T, h http.Handler, path string, data any) lifecycleResp {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"action": "call", "data": data, "meta": map[string]any{}})
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out lifecycleResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v body=%s", path, err, rec.Body.String())
	}
	return out
}

func TestCRUDLifecycleActions(t *testing.T) {
	testutil.NewTestDB(t, &demoItem{})
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	crud.RegisterActions[demoItem](g, "demo-items", crud.Opts[demoItem]{
		Searchable: []string{"name"},
		Sortable:   []string{"id", "created_at"},
		Protected:  []string{"TypeCode"},
	}, nil)

	// create
	created := lifecycleCall(t, r, "/api/v1/demo-items/create", map[string]any{"Name": "alpha", "TypeCode": "x"})
	if created.Code != 0 {
		t.Fatalf("create 失败: %+v", created)
	}
	var row demoItem
	if err := json.Unmarshal(created.Data, &row); err != nil || row.ID == 0 || row.Name != "alpha" {
		t.Fatalf("create 返回不正确: %+v err=%v", row, err)
	}

	// get
	got := lifecycleCall(t, r, "/api/v1/demo-items/get", map[string]any{"id": row.ID})
	if got.Code != 0 {
		t.Fatalf("get 失败: %+v", got)
	}
	missing := lifecycleCall(t, r, "/api/v1/demo-items/get", map[string]any{"id": 999999})
	if missing.Code != 40400 || missing.Message != "记录不存在" {
		t.Fatalf("get 不存在应返回 40400: %+v", missing)
	}

	// update（Protected 字段被忽略）
	updated := lifecycleCall(t, r, "/api/v1/demo-items/update", map[string]any{
		"id": row.ID, "Name": "beta", "TypeCode": "hacked",
	})
	if updated.Code != 0 {
		t.Fatalf("update 失败: %+v", updated)
	}
	var after demoItem
	if err := json.Unmarshal(updated.Data, &after); err != nil {
		t.Fatalf("unmarshal update: %v", err)
	}
	if after.Name != "beta" || after.TypeCode != "x" {
		t.Fatalf("update 结果不正确（Protected 应被忽略）: %+v", after)
	}
	updMissing := lifecycleCall(t, r, "/api/v1/demo-items/update", map[string]any{"id": 999999, "Name": "x"})
	if updMissing.Code != 40400 {
		t.Fatalf("update 不存在应返回 40400: %+v", updMissing)
	}

	// batchCreate / batchDelete
	batch := lifecycleCall(t, r, "/api/v1/demo-items/batchCreate", map[string]any{
		"items": []map[string]any{{"Name": "c", "TypeCode": "y"}, {"Name": "d", "TypeCode": "z"}},
	})
	if batch.Code != 0 {
		t.Fatalf("batchCreate 失败: %+v", batch)
	}
	var batchRows []demoItem
	if err := json.Unmarshal(batch.Data, &batchRows); err != nil || len(batchRows) != 2 {
		t.Fatalf("batchCreate 返回不正确: %+v err=%v", batchRows, err)
	}
	del := lifecycleCall(t, r, "/api/v1/demo-items/batchDelete", map[string]any{"ids": []int{batchRows[0].ID, batchRows[1].ID}})
	if del.Code != 0 {
		t.Fatalf("batchDelete 失败: %+v", del)
	}
	if check := lifecycleCall(t, r, "/api/v1/demo-items/get", map[string]any{"id": batchRows[0].ID}); check.Code != 40400 {
		t.Fatalf("batchDelete 后应查不到: %+v", check)
	}

	// 空批量参数校验
	if out := lifecycleCall(t, r, "/api/v1/demo-items/batchCreate", map[string]any{"items": []any{}}); out.Code != 40001 || out.Message != "items 为空" {
		t.Fatalf("空 batchCreate 应返回 40001: %+v", out)
	}
	if out := lifecycleCall(t, r, "/api/v1/demo-items/batchDelete", map[string]any{"ids": []int{}}); out.Code != 40001 || out.Message != "ids 为空" {
		t.Fatalf("空 batchDelete 应返回 40001: %+v", out)
	}

	// delete
	if out := lifecycleCall(t, r, "/api/v1/demo-items/delete", map[string]any{"id": row.ID}); out.Code != 0 {
		t.Fatalf("delete 失败: %+v", out)
	}
	if out := lifecycleCall(t, r, "/api/v1/demo-items/delete", map[string]any{"id": row.ID}); out.Code != 40400 {
		t.Fatalf("重复删除应返回 40400: %+v", out)
	}
}
