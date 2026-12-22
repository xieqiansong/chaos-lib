package dict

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

type dictResp struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func dictCall(t *testing.T, h http.Handler, path string, data any) dictResp {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"action": "call", "data": data, "meta": map[string]any{"page": 1, "pageSize": 10}})
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out dictResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return out
}

func TestDictHTTPContract(t *testing.T) {
	testutil.NewTestDB(t, &DictType{}, &DictData{})
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)

	// 创建类型
	tp := dictCall(t, r, "/api/v1/dict-types/create", map[string]any{"Name": "颜色", "Code": "color"})
	if tp.Code != 0 {
		t.Fatalf("dict-types create 失败: %+v", tp)
	}

	// 创建字典数据（带 typeCode 过滤键）
	data := dictCall(t, r, "/api/v1/dict-data/create", map[string]any{
		"TypeCode": "color", "Label": "红色", "Value": "red", "Sort": 1,
	})
	if data.Code != 0 {
		t.Fatalf("dict-data create 失败: %+v", data)
	}

	// 列表过滤 type_code
	list := dictCall(t, r, "/api/v1/dict-data/list?type_code=color", map[string]any{})
	if list.Code != 0 {
		t.Fatalf("dict-data list 失败: %+v", list)
	}
	var page struct {
		List []DictData `json:"list"`
	}
	if err := json.Unmarshal(list.Data, &page); err != nil || len(page.List) != 1 || page.List[0].Value != "red" {
		t.Fatalf("list 数据不正确: %+v err=%v", page, err)
	}

	// tree / options
	tree := dictCall(t, r, "/api/v1/dict-data/tree", map[string]any{"typeCode": "color"})
	if tree.Code != 0 {
		t.Fatalf("tree 失败: %+v", tree)
	}
	var nodes []DictNode
	if err := json.Unmarshal(tree.Data, &nodes); err != nil || len(nodes) != 1 || nodes[0].Value != "red" {
		t.Fatalf("tree 数据不正确: %+v err=%v", nodes, err)
	}

	missing := dictCall(t, r, "/api/v1/dict-data/tree", map[string]any{})
	if missing.Code != 40001 || missing.Message != "缺少 typeCode" {
		t.Fatalf("缺少 typeCode 应返回 40001: %+v", missing)
	}
}
