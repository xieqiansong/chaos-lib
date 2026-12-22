package crud_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"chaos-go/internal/framework/crud"
	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
)

type demoItem struct {
	crud.BaseModel
	Name     string
	TypeCode string
}

func (demoItem) TableName() string { return "demo_items" }

type listResp struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		List []struct {
			Name     string `json:"Name"`
			TypeCode string `json:"TypeCode"`
		} `json:"list"`
	} `json:"data"`
}

func callList(t *testing.T, h http.Handler, meta map[string]any) listResp {
	t.Helper()
	body, err := json.Marshal(map[string]any{"action": "list", "data": map[string]any{}, "meta": meta})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/demo-items/list", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out listResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response: %v, body=%s", err, rec.Body.String())
	}
	return out
}

func TestCRUDListFilterWhitelist(t *testing.T) {
	db := testutil.NewTestDB(t, &demoItem{})
	if err := db.Create(&demoItem{Name: "alpha", TypeCode: "x"}).Error; err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := db.Create(&demoItem{Name: "beta", TypeCode: "y"}).Error; err != nil {
		t.Fatalf("seed: %v", err)
	}

	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	crud.RegisterActions[demoItem](g, "demo-items", crud.Opts[demoItem]{
		Searchable: []string{"name"},
		Sortable:   []string{"id", "created_at"},
	}, nil)

	// 合法模型列可过滤
	got := callList(t, r, map[string]any{"page": 1, "pageSize": 10, "filter": map[string]any{"type_code": "x"}})
	if got.Code != 0 {
		t.Fatalf("合法过滤应成功，得到 %+v", got)
	}
	if len(got.Data.List) != 1 || got.Data.List[0].Name != "alpha" {
		t.Fatalf("过滤结果不正确: %+v", got.Data.List)
	}

	// 未在白名单中的列名拒绝（防止列名拼接注入）
	got = callList(t, r, map[string]any{
		"page": 1, "pageSize": 10,
		"filter": map[string]any{"type_code = 'x' OR 1=1 --": "x"},
	})
	if got.Code != 40001 || !strings.Contains(got.Message, "不支持的过滤字段") {
		t.Fatalf("非法过滤字段应被拒绝，得到 %+v", got)
	}
}
