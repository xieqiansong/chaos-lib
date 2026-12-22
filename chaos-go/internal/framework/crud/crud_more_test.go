package crud_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"chaos-go/internal/framework/crud"
	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/httpx"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
)

type hardItem struct {
	ID   int    `gorm:"primaryKey" json:"ID"`
	Name string `json:"Name"`
}

func (hardItem) TableName() string { return "hard_items" }

type crudAPIResp struct {
	Code      int             `json:"code"`
	Message   string          `json:"message"`
	Data      json.RawMessage `json:"data"`
	RequestID string          `json:"requestId"`
	Timestamp int64           `json:"timestamp"`
}

type listPagination struct {
	Page       int   `json:"page"`
	PageSize   int   `json:"page_size"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"total_pages"`
}

func newCRUDRouter[T any](prefix string, opts crud.Opts[T], toggle *crud.ToggleOpts) *web.Router {
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	crud.RegisterActions[T](g, prefix, opts, toggle)
	return r
}

func postEnvelope(t *testing.T, h http.Handler, path, requestID string, data any, meta map[string]any) (crudAPIResp, string) {
	t.Helper()
	reqBody := map[string]any{"action": "call", "data": data}
	if requestID != "" {
		reqBody["requestId"] = requestID
	}
	if meta != nil {
		reqBody["meta"] = meta
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out crudAPIResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v body=%s", path, err, rec.Body.String())
	}
	return out, rec.Body.String()
}

func callData(t *testing.T, h http.Handler, path string, data any) crudAPIResp {
	t.Helper()
	resp, _ := postEnvelope(t, h, path, "", data, map[string]any{})
	return resp
}

func callDataWithID(t *testing.T, h http.Handler, path, requestID string, data any, meta map[string]any) (crudAPIResp, string) {
	t.Helper()
	return postEnvelope(t, h, path, requestID, data, meta)
}

func decodeData(t *testing.T, resp crudAPIResp, out any) {
	t.Helper()
	if err := json.Unmarshal(resp.Data, out); err != nil {
		t.Fatalf("decode data: %v data=%s", err, string(resp.Data))
	}
}

func listRawResponse(t *testing.T, h http.Handler, path string, meta map[string]any) (json.RawMessage, listPagination, crudAPIResp) {
	t.Helper()
	resp, _ := postEnvelope(t, h, path, "", map[string]any{}, meta)
	if resp.Code != 0 {
		return nil, listPagination{}, resp
	}
	var wrapper struct {
		List       json.RawMessage `json:"list"`
		Pagination listPagination  `json:"pagination"`
	}
	decodeData(t, resp, &wrapper)
	return wrapper.List, wrapper.Pagination, resp
}

func namesOf(items []demoItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Name
	}
	return out
}

func TestCRUDListSearchLikeSortPaginationAndExplicitFilter(t *testing.T) {
	db := testutil.NewTestDB(t, &demoItem{})
	for _, it := range []demoItem{
		{Name: "alpha", TypeCode: "x"},
		{Name: "alphabet", TypeCode: "y"},
		{Name: "beta", TypeCode: "x"},
	} {
		if err := db.Create(&it).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	r := newCRUDRouter("demo-items", crud.Opts[demoItem]{
		Searchable: []string{"name", "type_code"},
		Sortable:   []string{"name", "id"},
		Filterable: []string{" TypeCode ", "   "},
	}, nil)
	const listPath = "/api/v1/demo-items/list"

	t.Run("keyword trimmed and OR across searchable", func(t *testing.T) {
		list, pag, resp := listRawResponse(t, r, listPath, map[string]any{"keyword": " alpha "})
		if resp.Code != 0 {
			t.Fatalf("keyword 查询失败: %+v", resp)
		}
		var items []demoItem
		if err := json.Unmarshal(list, &items); err != nil {
			t.Fatalf("decode list: %v", err)
		}
		got := namesOf(items)
		if len(got) != 2 || got[0] != "alphabet" || got[1] != "alpha" {
			t.Fatalf("keyword 结果 = %v", got)
		}
		if pag.Total != 2 || pag.Page != 1 || pag.PageSize != 20 || pag.TotalPages != 1 {
			t.Fatalf("默认分页不正确: %+v", pag)
		}
	})

	t.Run("keyword blank returns all", func(t *testing.T) {
		list, _, resp := listRawResponse(t, r, listPath, map[string]any{"keyword": "   "})
		if resp.Code != 0 {
			t.Fatalf("blank keyword 失败: %+v", resp)
		}
		var items []demoItem
		_ = json.Unmarshal(list, &items)
		if len(items) != 3 {
			t.Fatalf("len = %d, want 3", len(items))
		}
	})

	t.Run("like per searchable field", func(t *testing.T) {
		list, _, resp := listRawResponse(t, r, listPath, map[string]any{
			"like": map[string]any{"name": "lph", "other": "zzz"},
		})
		if resp.Code != 0 {
			t.Fatalf("like 查询失败: %+v", resp)
		}
		var items []demoItem
		_ = json.Unmarshal(list, &items)
		got := namesOf(items)
		if len(got) != 2 || got[0] != "alphabet" || got[1] != "alpha" {
			t.Fatalf("like 结果 = %v", got)
		}
	})

	t.Run("like blank values ignored", func(t *testing.T) {
		list, _, resp := listRawResponse(t, r, listPath, map[string]any{
			"like": map[string]any{"name": "  ", "type_code": ""},
		})
		if resp.Code != 0 {
			t.Fatalf("blank like 失败: %+v", resp)
		}
		var items []demoItem
		_ = json.Unmarshal(list, &items)
		if len(items) != 3 {
			t.Fatalf("blank like 应返回全部，得到 %d", len(items))
		}
	})

	t.Run("explicit filterable camel key accepted", func(t *testing.T) {
		list, _, resp := listRawResponse(t, r, listPath, map[string]any{
			"filter": map[string]any{"typeCode": "x"},
		})
		if resp.Code != 0 {
			t.Fatalf("显式白名单过滤失败: %+v", resp)
		}
		var items []demoItem
		_ = json.Unmarshal(list, &items)
		got := namesOf(items)
		if len(got) != 2 || got[0] != "beta" || got[1] != "alpha" {
			t.Fatalf("filter 结果 = %v", got)
		}
	})

	t.Run("model column rejected when explicit filterable set", func(t *testing.T) {
		_, _, resp := listRawResponse(t, r, listPath, map[string]any{
			"filter": map[string]any{"name": "alpha"},
		})
		if resp.Code != 40001 || !strings.Contains(resp.Message, "不支持的过滤字段: name") {
			t.Fatalf("显式白名单未包含的模型列应拒绝: %+v", resp)
		}
	})

	t.Run("nil filter values skipped before whitelist", func(t *testing.T) {
		list, _, resp := listRawResponse(t, r, listPath, map[string]any{
			"filter": map[string]any{"name": nil, "bogus": nil},
		})
		if resp.Code != 0 {
			t.Fatalf("nil filter 应跳过: %+v", resp)
		}
		var items []demoItem
		_ = json.Unmarshal(list, &items)
		if len(items) != 3 {
			t.Fatalf("nil filter 应返回全部，得到 %d", len(items))
		}
	})

	t.Run("sort desc and asc", func(t *testing.T) {
		list, _, resp := listRawResponse(t, r, listPath, map[string]any{"sort": "name", "order": "desc"})
		if resp.Code != 0 {
			t.Fatalf("sort 失败: %+v", resp)
		}
		var items []demoItem
		_ = json.Unmarshal(list, &items)
		got := namesOf(items)
		want := []string{"beta", "alphabet", "alpha"}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("desc 排序 = %v, want %v", got, want)
		}

		list, _, _ = listRawResponse(t, r, listPath, map[string]any{"sort": "id", "order": "asc"})
		items = nil
		_ = json.Unmarshal(list, &items)
		got = namesOf(items)
		want = []string{"alpha", "alphabet", "beta"}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("asc 排序 = %v, want %v", got, want)
		}
	})

	t.Run("unsortable falls back to default id desc", func(t *testing.T) {
		list, _, resp := listRawResponse(t, r, listPath, map[string]any{"sort": "password", "order": "asc"})
		if resp.Code != 0 {
			t.Fatalf("非法 sort 不应报错: %+v", resp)
		}
		var items []demoItem
		_ = json.Unmarshal(list, &items)
		got := namesOf(items)
		want := []string{"beta", "alphabet", "alpha"}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("默认排序 = %v, want %v", got, want)
		}
	})

	t.Run("pagination defaults for out of range values", func(t *testing.T) {
		list, pag, resp := listRawResponse(t, r, listPath, map[string]any{"page": 0, "pageSize": 5000})
		if resp.Code != 0 {
			t.Fatalf("分页查询失败: %+v", resp)
		}
		var items []demoItem
		_ = json.Unmarshal(list, &items)
		if len(items) != 3 {
			t.Fatalf("len(items) = %d, want 3", len(items))
		}
		if pag.Page != 1 || pag.PageSize != 20 || pag.Total != 3 || pag.TotalPages != 1 {
			t.Fatalf("默认分页不正确: %+v", pag)
		}
	})

	t.Run("pagination page 2 pageSize 2", func(t *testing.T) {
		list, pag, resp := listRawResponse(t, r, listPath, map[string]any{"page": 2, "pageSize": 2})
		if resp.Code != 0 {
			t.Fatalf("分页查询失败: %+v", resp)
		}
		var items []demoItem
		_ = json.Unmarshal(list, &items)
		if len(items) != 1 || items[0].Name != "alpha" {
			t.Fatalf("第二页结果不正确: %v", namesOf(items))
		}
		if pag.Page != 2 || pag.PageSize != 2 || pag.Total != 3 || pag.TotalPages != 2 {
			t.Fatalf("分页信息不正确: %+v", pag)
		}
	})
}

func TestCRUDListDefaultOrderToResponseAndFirstElem(t *testing.T) {
	db := testutil.NewTestDB(t, &demoItem{})
	for _, it := range []demoItem{
		{Name: "zeta", TypeCode: "x"},
		{Name: "alpha", TypeCode: "y"},
		{Name: "mid", TypeCode: "x"},
	} {
		if err := db.Create(&it).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	opts := crud.Opts[demoItem]{
		DefaultOrder: "name ASC",
		ToResponse: func(rows []*demoItem) any {
			names := make([]string, len(rows))
			for i, row := range rows {
				names[i] = row.Name
			}
			return names
		},
	}
	r := newCRUDRouter("demo-items", opts, nil)

	list, pag, resp := listRawResponse(t, r, "/api/v1/demo-items/list", map[string]any{})
	if resp.Code != 0 {
		t.Fatalf("list 失败: %+v", resp)
	}
	var names []string
	if err := json.Unmarshal(list, &names); err != nil {
		t.Fatalf("decode toResponse list: %v", err)
	}
	if strings.Join(names, ",") != "alpha,mid,zeta" {
		t.Fatalf("DefaultOrder 结果 = %v", names)
	}
	if pag.Total != 3 {
		t.Fatalf("total = %d", pag.Total)
	}

	// get 走 viewOne -> firstElem 取 ToResponse 切片首元素
	var first demoItem
	if err := db.Where("name = ?", "alpha").First(&first).Error; err != nil {
		t.Fatalf("load alpha: %v", err)
	}
	got := callData(t, r, "/api/v1/demo-items/get", map[string]any{"id": first.ID})
	if got.Code != 0 {
		t.Fatalf("get 失败: %+v", got)
	}
	var gotName string
	decodeData(t, got, &gotName)
	if gotName != "alpha" {
		t.Fatalf("get ToResponse = %q, want alpha", gotName)
	}

	// ToResponse 返回非切片：firstElem 原样返回
	rMap := newCRUDRouter("demo-items", crud.Opts[demoItem]{
		ToResponse: func(rows []*demoItem) any {
			return map[string]any{"name": rows[0].Name, "count": len(rows)}
		},
	}, nil)
	got = callData(t, rMap, "/api/v1/demo-items/get", map[string]any{"id": first.ID})
	if got.Code != 0 {
		t.Fatalf("get map ToResponse 失败: %+v", got)
	}
	var gotMap map[string]any
	decodeData(t, got, &gotMap)
	if gotMap["name"] != "alpha" || gotMap["count"] != float64(1) {
		t.Fatalf("ToResponse map = %v", gotMap)
	}

	// ToResponse 返回空切片：firstElem 返回原始切片（长度 0）
	rEmpty := newCRUDRouter("demo-items", crud.Opts[demoItem]{
		ToResponse: func(rows []*demoItem) any {
			return []string{}
		},
	}, nil)
	got = callData(t, rEmpty, "/api/v1/demo-items/get", map[string]any{"id": first.ID})
	if got.Code != 0 {
		t.Fatalf("get empty ToResponse 失败: %+v", got)
	}
	var empty []string
	decodeData(t, got, &empty)
	if len(empty) != 0 {
		t.Fatalf("空切片 ToResponse 长度应为 0: %v", empty)
	}
}

func TestCRUDListInternalErrorAndRequestID(t *testing.T) {
	testutil.NewTestDB(t) // 未建表，触发查询失败
	r := newCRUDRouter("demo-items", crud.Opts[demoItem]{}, nil)

	resp, body := callDataWithID(t, r, "/api/v1/demo-items/list", "rid-list", map[string]any{}, map[string]any{})
	if resp.Code != 50000 || resp.Message != "服务器内部错误" {
		t.Fatalf("内部错误应隐藏详情: %+v", resp)
	}
	if resp.RequestID != "rid-list" {
		t.Fatalf("requestId = %q, want rid-list", resp.RequestID)
	}
	if strings.Contains(body, "no such table") {
		t.Fatalf("响应泄露 SQL 细节: %s", body)
	}
}

func TestCRUDBindErrorsForAllActions(t *testing.T) {
	testutil.NewTestDB(t, &demoItem{})
	setterCalls := 0
	toggle := &crud.ToggleOpts{Setter: func(id int, status bool) (any, error) {
		setterCalls++
		return map[string]any{"id": id, "status": status}, nil
	}}
	r := newCRUDRouter("demo-items", crud.Opts[demoItem]{}, toggle)

	cases := []struct {
		name string
		path string
		data any
	}{
		{"get", "/api/v1/demo-items/get", []any{1}},
		{"create", "/api/v1/demo-items/create", []any{1}},
		{"update", "/api/v1/demo-items/update", []any{1}},
		{"delete", "/api/v1/demo-items/delete", []any{1}},
		{"batchCreate", "/api/v1/demo-items/batchCreate", map[string]any{"items": 1}},
		{"batchDelete", "/api/v1/demo-items/batchDelete", map[string]any{"ids": "x"}},
		{"status", "/api/v1/demo-items/status", map[string]any{"id": "not-int", "status": true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := callData(t, r, tc.path, tc.data)
			if resp.Code != 40001 || resp.Message == "" {
				t.Fatalf("绑定失败应返回 40001: %+v", resp)
			}
		})
	}
	if setterCalls != 0 {
		t.Fatalf("绑定失败不应调用 Setter，calls=%d", setterCalls)
	}
}

func TestCRUDInternalErrorsWithMissingTable(t *testing.T) {
	testutil.NewTestDB(t) // 无表
	r := newCRUDRouter("demo-items", crud.Opts[demoItem]{}, nil)

	cases := []struct {
		name string
		path string
		data any
		want int
		msg  string
	}{
		{"create", "/api/v1/demo-items/create", map[string]any{"Name": "x", "TypeCode": "t"}, 50000, "服务器内部错误"},
		{"batchCreate", "/api/v1/demo-items/batchCreate", map[string]any{"items": []map[string]any{{"Name": "x", "TypeCode": "t"}}}, 50000, "服务器内部错误"},
		{"batchDelete", "/api/v1/demo-items/batchDelete", map[string]any{"ids": []int{1}}, 50000, "服务器内部错误"},
		{"delete missing row", "/api/v1/demo-items/delete", map[string]any{"id": 1}, 40400, "记录不存在"},
		{"update missing row", "/api/v1/demo-items/update", map[string]any{"id": 1, "Name": "x"}, 40400, "记录不存在"},
		{"get missing row", "/api/v1/demo-items/get", map[string]any{"id": 1}, 40400, "记录不存在"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp, body := callDataWithID(t, r, tc.path, "rid-"+tc.name, tc.data, map[string]any{})
			if resp.Code != tc.want || resp.Message != tc.msg {
				t.Fatalf("响应不正确: %+v, want code=%d msg=%q", resp, tc.want, tc.msg)
			}
			if strings.Contains(body, "no such table") {
				t.Fatalf("响应泄露 SQL 细节: %s", body)
			}
			if resp.RequestID != "rid-"+tc.name {
				t.Fatalf("requestId = %q", resp.RequestID)
			}
		})
	}
}

func TestCRUDUpdateDeleteInternalErrorsWithTriggers(t *testing.T) {
	t.Run("update failure rolls back", func(t *testing.T) {
		db := testutil.NewTestDB(t, &demoItem{})
		row := demoItem{Name: "alpha", TypeCode: "x"}
		if err := db.Create(&row).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}
		if err := db.Exec(`CREATE TRIGGER fail_update BEFORE UPDATE ON demo_items BEGIN SELECT RAISE(ABORT, 'update blocked'); END`).Error; err != nil {
			t.Fatalf("create trigger: %v", err)
		}
		r := newCRUDRouter("demo-items", crud.Opts[demoItem]{}, nil)
		resp, body := callDataWithID(t, r, "/api/v1/demo-items/update", "rid-upd", map[string]any{"id": row.ID, "Name": "changed"}, map[string]any{})
		if resp.Code != 50000 || resp.Message != "服务器内部错误" {
			t.Fatalf("更新失败应隐藏详情: %+v", resp)
		}
		if strings.Contains(body, "update blocked") {
			t.Fatalf("响应泄露底层错误: %s", body)
		}
		var after demoItem
		if err := db.First(&after, row.ID).Error; err != nil {
			t.Fatalf("reload: %v", err)
		}
		if after.Name != "alpha" {
			t.Fatalf("更新失败应回滚，得到 %q", after.Name)
		}
	})

	t.Run("delete and batchDelete failure roll back", func(t *testing.T) {
		db := testutil.NewTestDB(t, &hardItem{})
		row := hardItem{Name: "a"}
		if err := db.Create(&row).Error; err != nil {
			t.Fatalf("seed: %v", err)
		}
		if err := db.Exec(`CREATE TRIGGER fail_delete BEFORE DELETE ON hard_items BEGIN SELECT RAISE(ABORT, 'delete blocked'); END`).Error; err != nil {
			t.Fatalf("create trigger: %v", err)
		}
		r := newCRUDRouter("items", crud.Opts[hardItem]{}, nil)

		resp, _ := postEnvelope(t, r, "/api/v1/items/delete", "rid-del", map[string]any{"id": row.ID}, map[string]any{})
		if resp.Code != 50000 || resp.Message != "服务器内部错误" {
			t.Fatalf("删除失败应隐藏详情: %+v", resp)
		}
		var count int64
		db.Model(&hardItem{}).Count(&count)
		if count != 1 {
			t.Fatalf("删除失败应回滚，count=%d", count)
		}

		resp, _ = postEnvelope(t, r, "/api/v1/items/batchDelete", "rid-bdel", map[string]any{"ids": []int{row.ID}}, map[string]any{})
		if resp.Code != 50000 || resp.Message != "服务器内部错误" {
			t.Fatalf("批量删除失败应隐藏详情: %+v", resp)
		}
		count = 0
		db.Model(&hardItem{}).Count(&count)
		if count != 1 {
			t.Fatalf("批量删除失败应回滚，count=%d", count)
		}
	})
}

func TestCRUDHooksLifecycle(t *testing.T) {
	db := testutil.NewTestDB(t, &demoItem{})
	var (
		events          []string
		beforeCreateErr error
		afterCreateErr  error
		beforeUpdateErr error
		afterUpdateErr  error
		afterDeleteErr  error
		deletedID       int
	)
	r := newCRUDRouter("demo-items", crud.Opts[demoItem]{
		Protected: []string{"TypeCode"},
		BeforeCreate: func(row *demoItem) error {
			events = append(events, "beforeCreate")
			if beforeCreateErr != nil {
				return beforeCreateErr
			}
			if row.Name == "modify" {
				row.TypeCode = "fixed"
			}
			return nil
		},
		AfterCreate: func(row *demoItem) error {
			events = append(events, "afterCreate")
			if row.ID == 0 {
				t.Errorf("AfterCreate 应在提交后执行，row.ID 不应为 0")
			}
			return afterCreateErr
		},
		BeforeUpdate: func(row *demoItem) error {
			events = append(events, "beforeUpdate")
			return beforeUpdateErr
		},
		AfterUpdate: func(row *demoItem) error {
			events = append(events, "afterUpdate")
			return afterUpdateErr
		},
		AfterDelete: func(row *demoItem) error {
			events = append(events, "afterDelete")
			deletedID = row.ID
			return afterDeleteErr
		},
	}, nil)

	t.Run("BeforeCreate error rejects create", func(t *testing.T) {
		events = nil
		beforeCreateErr = errors.New("create rejected")
		resp := callData(t, r, "/api/v1/demo-items/create", map[string]any{"Name": "blocked", "TypeCode": "t"})
		beforeCreateErr = nil
		if resp.Code != 40001 || resp.Message != "create rejected" {
			t.Fatalf("BeforeCreate 错误应拒绝: %+v", resp)
		}
		var count int64
		db.Model(&demoItem{}).Count(&count)
		if count != 0 {
			t.Fatalf("校验失败不应落库，count=%d", count)
		}
		if strings.Join(events, ",") != "beforeCreate" {
			t.Fatalf("事件 = %v", events)
		}
	})

	var createdID int
	t.Run("BeforeCreate mutation and AfterCreate error still succeeds", func(t *testing.T) {
		events = nil
		afterCreateErr = errors.New("after create failed")
		resp := callData(t, r, "/api/v1/demo-items/create", map[string]any{"Name": "modify", "TypeCode": "t"})
		afterCreateErr = nil
		if resp.Code != 0 {
			t.Fatalf("AfterCreate 出错不应影响创建结果: %+v", resp)
		}
		var row demoItem
		decodeData(t, resp, &row)
		if row.ID == 0 || row.TypeCode != "fixed" {
			t.Fatalf("BeforeCreate 修改未生效: %+v", row)
		}
		createdID = row.ID
		if strings.Join(events, ",") != "beforeCreate,afterCreate" {
			t.Fatalf("事件 = %v", events)
		}
	})

	t.Run("BeforeUpdate error rejects update", func(t *testing.T) {
		events = nil
		beforeUpdateErr = errors.New("update rejected")
		resp := callData(t, r, "/api/v1/demo-items/update", map[string]any{"id": createdID, "Name": "blocked"})
		beforeUpdateErr = nil
		if resp.Code != 40001 || resp.Message != "update rejected" {
			t.Fatalf("BeforeUpdate 错误应拒绝: %+v", resp)
		}
		if strings.Join(events, ",") != "beforeUpdate" {
			t.Fatalf("事件 = %v", events)
		}
		var row demoItem
		db.First(&row, createdID)
		if row.Name != "modify" {
			t.Fatalf("校验失败不应修改，得到 %q", row.Name)
		}
	})

	t.Run("AfterUpdate error logged only and delete AfterDelete sees row", func(t *testing.T) {
		events = nil
		afterUpdateErr = errors.New("after update failed")
		resp := callData(t, r, "/api/v1/demo-items/update", map[string]any{
			"id": createdID, "Name": "beta", "TypeCode": "hacked",
		})
		afterUpdateErr = nil
		if resp.Code != 0 {
			t.Fatalf("AfterUpdate 出错不应影响更新结果: %+v", resp)
		}
		var row demoItem
		decodeData(t, resp, &row)
		if row.Name != "beta" || row.TypeCode != "fixed" {
			t.Fatalf("更新结果不正确（Protected 应忽略）: %+v", row)
		}
		if strings.Join(events, ",") != "beforeUpdate,afterUpdate" {
			t.Fatalf("事件 = %v", events)
		}

		events = nil
		afterDeleteErr = errors.New("after delete failed")
		resp = callData(t, r, "/api/v1/demo-items/delete", map[string]any{"id": createdID})
		afterDeleteErr = nil
		if resp.Code != 0 {
			t.Fatalf("AfterDelete 出错不应影响删除结果: %+v", resp)
		}
		if deletedID != createdID {
			t.Fatalf("AfterDelete 收到 id=%d, want %d", deletedID, createdID)
		}
		var count int64
		db.Model(&demoItem{}).Where("id = ?", createdID).Count(&count)
		if count != 0 {
			t.Fatalf("删除应已提交，count=%d", count)
		}
	})
}

func TestCRUDUpdateAfterUpdateCompatibility(t *testing.T) {
	t.Run("legacy AfterUpdate error blocks update", func(t *testing.T) {
		db := testutil.NewTestDB(t, &demoItem{})
		row := demoItem{Name: "alpha", TypeCode: "x"}
		db.Create(&row)
		calls := 0
		r := newCRUDRouter("demo-items", crud.Opts[demoItem]{
			AfterUpdate: func(*demoItem) error {
				calls++
				return errors.New("legacy check failed")
			},
		}, nil)
		resp := callData(t, r, "/api/v1/demo-items/update", map[string]any{"id": row.ID, "Name": "changed"})
		if resp.Code != 40001 || resp.Message != "legacy check failed" {
			t.Fatalf("兼容校验应阻止更新: %+v", resp)
		}
		if calls != 1 {
			t.Fatalf("校验阶段调用次数 = %d, want 1", calls)
		}
		var after demoItem
		db.First(&after, row.ID)
		if after.Name != "alpha" {
			t.Fatalf("更新应被阻止，得到 %q", after.Name)
		}
	})

	t.Run("legacy AfterUpdate success still updates", func(t *testing.T) {
		db := testutil.NewTestDB(t, &demoItem{})
		row := demoItem{Name: "alpha", TypeCode: "x"}
		db.Create(&row)
		calls := 0
		r := newCRUDRouter("demo-items", crud.Opts[demoItem]{
			AfterUpdate: func(*demoItem) error {
				calls++
				return nil
			},
		}, nil)
		resp := callData(t, r, "/api/v1/demo-items/update", map[string]any{"id": row.ID, "Name": "changed"})
		if resp.Code != 0 {
			t.Fatalf("更新应成功: %+v", resp)
		}
		if calls < 1 {
			t.Fatalf("AfterUpdate 兼容钩子应被调用")
		}
		var after demoItem
		db.First(&after, row.ID)
		if after.Name != "changed" {
			t.Fatalf("更新未生效: %q", after.Name)
		}
	})
}

func TestCRUDBatchCreateBeforeCreateFailure(t *testing.T) {
	db := testutil.NewTestDB(t, &demoItem{})
	calls := 0
	hookErr := errors.New("bad item")
	r := newCRUDRouter("demo-items", crud.Opts[demoItem]{
		BeforeCreate: func(row *demoItem) error {
			calls++
			if row.Name == "bad" {
				return hookErr
			}
			return nil
		},
	}, nil)

	resp := callData(t, r, "/api/v1/demo-items/batchCreate", map[string]any{
		"items": []map[string]any{{"Name": "good"}, {"Name": "bad"}, {"Name": "later"}},
	})
	if resp.Code != 40001 || resp.Message != "bad item" {
		t.Fatalf("BeforeCreate 失败应拒绝整批: %+v", resp)
	}
	if calls != 2 {
		t.Fatalf("BeforeCreate 调用次数 = %d, want 2", calls)
	}
	var count int64
	db.Model(&demoItem{}).Count(&count)
	if count != 0 {
		t.Fatalf("批量创建失败不应落库，count=%d", count)
	}

	resp = callData(t, r, "/api/v1/demo-items/batchCreate", map[string]any{
		"items": []map[string]any{{"Name": "good1"}, {"Name": "good2"}},
	})
	if resp.Code != 0 {
		t.Fatalf("批量创建应成功: %+v", resp)
	}
	count = 0
	db.Model(&demoItem{}).Count(&count)
	if count != 2 {
		t.Fatalf("count = %d, want 2", count)
	}
}

func TestCRUDStatusAction(t *testing.T) {
	testutil.NewTestDB(t)
	sentinel := errors.New("boom")
	invalidState := errors.New("invalid state")
	var lastID int
	var lastStatus bool
	toggle := &crud.ToggleOpts{
		Setter: func(id int, status bool) (any, error) {
			lastID, lastStatus = id, status
			switch id {
			case 1, 7:
				return map[string]any{"id": id, "status": status}, nil
			case 2:
				return nil, fmt.Errorf("wrap: %w", sentinel)
			case 3:
				return nil, invalidState
			default:
				return nil, errors.New("db secret detail")
			}
		},
		ErrRules: []httpx.ErrRule{
			{Status: http.StatusBadRequest, Msg: "nil rule ignored"},
			{Err: sentinel, Status: http.StatusConflict, Msg: "状态冲突"},
			{Err: invalidState, Status: http.StatusBadRequest},
		},
	}
	r := newCRUDRouter("demo-items", crud.Opts[demoItem]{}, toggle)
	const statusPath = "/api/v1/demo-items/status"

	t.Run("success passes id and status", func(t *testing.T) {
		resp := callData(t, r, statusPath, map[string]any{"id": 1, "status": true})
		if resp.Code != 0 {
			t.Fatalf("成功响应不正确: %+v", resp)
		}
		if lastID != 1 || !lastStatus {
			t.Fatalf("Setter 参数 = (%d, %v)", lastID, lastStatus)
		}
		var data map[string]any
		decodeData(t, resp, &data)
		if data["id"] != float64(1) || data["status"] != true {
			t.Fatalf("data = %v", data)
		}

		resp = callData(t, r, statusPath, map[string]any{"id": 7, "status": false})
		if resp.Code != 0 || lastID != 7 || lastStatus {
			t.Fatalf("false 状态传递不正确: resp=%+v last=(%d,%v)", resp, lastID, lastStatus)
		}
	})

	t.Run("rule with custom message and wrapped error", func(t *testing.T) {
		resp := callData(t, r, statusPath, map[string]any{"id": 2, "status": true})
		if resp.Code != 40900 || resp.Message != "状态冲突" {
			t.Fatalf("规则映射不正确: %+v", resp)
		}
	})

	t.Run("rule with empty message uses err text", func(t *testing.T) {
		resp := callData(t, r, statusPath, map[string]any{"id": 3, "status": true})
		if resp.Code != 40001 || resp.Message != "invalid state" {
			t.Fatalf("空 Msg 规则应回退 err.Error(): %+v", resp)
		}
	})

	t.Run("unmatched error hides internal detail", func(t *testing.T) {
		resp, body := postEnvelope(t, r, statusPath, "rid-status", map[string]any{"id": 4, "status": true}, map[string]any{})
		if resp.Code != 50000 || resp.Message != "服务器内部错误" {
			t.Fatalf("未匹配错误应返回统一 500: %+v", resp)
		}
		if strings.Contains(body, "db secret detail") {
			t.Fatalf("响应泄露内部错误: %s", body)
		}
		if resp.RequestID != "rid-status" {
			t.Fatalf("requestId = %q", resp.RequestID)
		}
	})
}

func TestCRUDCustomV1Handlers(t *testing.T) {
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	var gotQuery string
	crud.RegisterActions[demoItem](g, "demo-items", crud.Opts[demoItem]{
		V1ListHandler: func(c *web.Context) {
			gotQuery = c.Request.URL.RawQuery
			c.JSON(http.StatusOK, map[string]string{"custom": "list"})
		},
		V1CreateHandler: func(c *web.Context) {
			c.JSON(http.StatusOK, map[string]string{"custom": "create"})
		},
	}, nil)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/demo-items/list",
		strings.NewReader(`{"data":{},"meta":{"pageSize":10,"name":"x"}}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"custom":"list"`) {
		t.Fatalf("V1ListHandler 响应不正确: %s", rec.Body.String())
	}
	if !strings.Contains(gotQuery, "page_size=10") || !strings.Contains(gotQuery, "name=x") {
		t.Fatalf("V1ListHandler 前应执行 MetaToQuery，query=%q", gotQuery)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/demo-items/create", strings.NewReader(`{"data":{}}`))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"custom":"create"`) {
		t.Fatalf("V1CreateHandler 响应不正确: %s", rec.Body.String())
	}
}

func TestCRUDBaseModelDeleted(t *testing.T) {
	if (crud.BaseModel{}).Deleted() {
		t.Fatalf("IsDeleted=0 不应视为已删除")
	}
	if !(crud.BaseModel{IsDeleted: 1}).Deleted() {
		t.Fatalf("IsDeleted=1 应视为已删除")
	}
}
