package items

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

type itResp struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func itCall(t *testing.T, h http.Handler, path string, data any) itResp {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"action": "call", "data": data, "meta": map[string]any{"page": 1, "pageSize": 10}})
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out itResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", path, rec.Body.String())
	}
	return out
}

func TestItemsHTTPContract(t *testing.T) {
	testutil.NewTestDB(t, &Category{}, &Location{}, &Item{}, &ItemRecord{}, &ItemAssembly{})
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)

	empty := itCall(t, r, "/api/v1/items/list", map[string]any{})
	if empty.Code != 0 {
		t.Fatalf("items/list 失败: %+v", empty)
	}

	created := itCall(t, r, "/api/v1/items/create", map[string]any{
		"Name": "鼠标", "Quantity": 2, "Unit": "个", "ItemType": ItemTypeDurable,
	})
	if created.Code != 0 {
		t.Fatalf("items/create 失败: %+v", created)
	}

	list := itCall(t, r, "/api/v1/items/list", map[string]any{})
	if list.Code != 0 {
		t.Fatalf("items/list 失败: %+v", list)
	}
	var page struct {
		List []Item `json:"list"`
	}
	if err := json.Unmarshal(list.Data, &page); err != nil || len(page.List) != 1 || page.List[0].Name != "鼠标" {
		t.Fatalf("items 列表不正确: %+v err=%v", page, err)
	}

	records := itCall(t, r, "/api/v1/item-records/list", map[string]any{})
	if records.Code != 0 {
		t.Fatalf("item-records/list 失败: %+v", records)
	}
}
