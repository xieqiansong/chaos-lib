package dbmonitor

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"chaos-go/internal/framework/config"
	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/pagination"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
	"gorm.io/gorm"
)

type monitorAPIResp struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

type monitorPageData struct {
	List       []TableStat `json:"list"`
	Pagination struct {
		Page       int   `json:"page"`
		PageSize   int   `json:"page_size"`
		Total      int64 `json:"total"`
		TotalPages int   `json:"total_pages"`
	} `json:"pagination"`
}

func setupMonitorSQLite(t *testing.T) *gorm.DB {
	t.Helper()
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	dbPath := filepath.Join(t.TempDir(), "monitor.db")
	content := fmt.Sprintf("db:\n  type: sqlite\n  path: %q\n", filepath.ToSlash(dbPath))
	if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CONFIG_FILE", cfgPath)
	cfg := config.GetConfig()
	old := cfg.Database
	cfg.Database = config.DatabaseConfig{Type: "sqlite", Path: dbPath}
	t.Cleanup(func() { cfg.Database = old })

	db := testutil.NewTestDB(t)
	stmts := []string{
		`CREATE TABLE monitor_items (id INTEGER PRIMARY KEY, name TEXT NOT NULL, price INTEGER DEFAULT 0)`,
		`CREATE INDEX idx_monitor_name ON monitor_items(name)`,
		`CREATE TABLE no_index_table (id INTEGER PRIMARY KEY, label TEXT)`,
		`CREATE TABLE orders (id INTEGER PRIMARY KEY, amount INTEGER)`,
		`INSERT INTO monitor_items (name, price) VALUES ('a', 1), ('b', 2), ('c', 3)`,
		`INSERT INTO orders (amount) VALUES (5), (6)`,
	}
	for _, stmt := range stmts {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatalf("exec %q: %v", stmt, err)
		}
	}
	return db
}

func withPostgresType(t *testing.T) func() {
	t.Helper()
	cfg := config.GetConfig()
	old := cfg.Database
	cfg.Database.Type = "postgres"
	return func() { cfg.Database = old }
}

func newMonitorRouter() *web.Router {
	r := web.NewRouter()
	r.EnableGzip(false)
	r.Use(envelope.Middleware())
	RegisterV1(r.Group("/v1"))
	r.GET("/tables", ListTables)
	r.GET("/tables/:name", GetTableDetail)
	return r
}

func doMonitorJSON(t *testing.T, r http.Handler, method, path, body string) monitorAPIResp {
	t.Helper()
	var req *http.Request
	if body != "" {
		req = httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s %s http status = %d, body=%s", method, path, rec.Code, rec.Body.String())
	}
	var out monitorAPIResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response %q: %v", rec.Body.String(), err)
	}
	return out
}

func TestDBMonitorHTTPHandlers(t *testing.T) {
	setupMonitorSQLite(t)
	r := newMonitorRouter()

	t.Run("overview success", func(t *testing.T) {
		out := doMonitorJSON(t, r, http.MethodPost, "/v1/db-monitors/overview", `{"action":"overview","data":{}}`)
		if out.Code != 0 {
			t.Fatalf("code = %d msg=%s", out.Code, out.Message)
		}
		var ov DbOverview
		if err := json.Unmarshal(out.Data, &ov); err != nil {
			t.Fatal(err)
		}
		if ov.DbType != "sqlite" || ov.Version == "" || ov.TableCount < 3 || ov.TotalRows < 5 {
			t.Fatalf("overview 不正确: %+v", ov)
		}
	})

	t.Run("listTablesV1 success", func(t *testing.T) {
		body := `{"action":"list","data":{},"meta":{"name":"monitor","sort":"rows","order":"desc","page":1,"pageSize":1}}`
		out := doMonitorJSON(t, r, http.MethodPost, "/v1/db-monitors/listTables", body)
		if out.Code != 0 {
			t.Fatalf("code = %d msg=%s", out.Code, out.Message)
		}
		var page monitorPageData
		if err := json.Unmarshal(out.Data, &page); err != nil {
			t.Fatal(err)
		}
		if len(page.List) != 1 || page.List[0].Name != "monitor_items" || page.List[0].Rows != 3 {
			t.Fatalf("list 不正确: %+v", page.List)
		}
		if page.Pagination.Page != 1 || page.Pagination.PageSize != 1 || page.Pagination.Total != 1 || page.Pagination.TotalPages != 1 {
			t.Fatalf("pagination 不正确: %+v", page.Pagination)
		}
	})

	t.Run("listTablesV1 defaults", func(t *testing.T) {
		body := `{"data":{},"meta":{"name":"","sort":"name","order":"asc","page":0,"pageSize":5000}}`
		out := doMonitorJSON(t, r, http.MethodPost, "/v1/db-monitors/listTables", body)
		if out.Code != 0 {
			t.Fatalf("code = %d msg=%s", out.Code, out.Message)
		}
		var page monitorPageData
		if err := json.Unmarshal(out.Data, &page); err != nil {
			t.Fatal(err)
		}
		if page.Pagination.Page != 1 || page.Pagination.PageSize != pagination.DefaultPageSize || len(page.List) < 3 {
			t.Fatalf("默认分页不正确: %+v", page)
		}
	})

	t.Run("getTableV1 success", func(t *testing.T) {
		out := doMonitorJSON(t, r, http.MethodPost, "/v1/db-monitors/getTable", `{"data":{"name":"monitor_items"}}`)
		if out.Code != 0 {
			t.Fatalf("code = %d msg=%s", out.Code, out.Message)
		}
		var detail TableDetail
		if err := json.Unmarshal(out.Data, &detail); err != nil {
			t.Fatal(err)
		}
		if detail.Name != "monitor_items" || len(detail.Columns) != 3 || len(detail.Indexes) < 1 || detail.Rows != 3 {
			t.Fatalf("detail 不正确: %+v", detail)
		}
	})

	t.Run("getTableV1 without index keeps empty arrays", func(t *testing.T) {
		out := doMonitorJSON(t, r, http.MethodPost, "/v1/db-monitors/getTable", `{"data":{"name":"no_index_table"}}`)
		if out.Code != 0 {
			t.Fatalf("code = %d msg=%s", out.Code, out.Message)
		}
		var detail TableDetail
		if err := json.Unmarshal(out.Data, &detail); err != nil {
			t.Fatal(err)
		}
		if detail.Indexes == nil || len(detail.Indexes) != 0 || len(detail.Columns) != 2 || detail.IndexCount != 0 {
			t.Fatalf("无索引表 detail 不正确: %+v", detail)
		}
	})

	t.Run("getTableV1 errors", func(t *testing.T) {
		cases := []struct {
			name string
			body string
			code int
			msg  string
		}{
			{name: "empty name", body: `{"data":{}}`, code: 40001, msg: "表名不能为空"},
			{name: "invalid name", body: `{"data":{"name":"bad/name"}}`, code: 40001, msg: "非法的表名"},
			{name: "missing table", body: `{"data":{"name":"missing_table"}}`, code: 40400, msg: "表不存在"},
			{name: "malformed body", body: `not-json`, code: 40001, msg: "表名不能为空"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				out := doMonitorJSON(t, r, http.MethodPost, "/v1/db-monitors/getTable", tc.body)
				if out.Code != tc.code || out.Message != tc.msg {
					t.Fatalf("code=%d msg=%q, want code=%d msg=%q", out.Code, out.Message, tc.code, tc.msg)
				}
			})
		}
	})

	t.Run("legacy ListTables", func(t *testing.T) {
		out := doMonitorJSON(t, r, http.MethodGet, "/tables?name=monitor&sort=rows&order=desc&page=1&page_size=1", "")
		if out.Code != 0 {
			t.Fatalf("code = %d msg=%s", out.Code, out.Message)
		}
		var page monitorPageData
		if err := json.Unmarshal(out.Data, &page); err != nil {
			t.Fatal(err)
		}
		if len(page.List) != 1 || page.List[0].Name != "monitor_items" || page.Pagination.Total != 1 {
			t.Fatalf("legacy list 不正确: %+v", page)
		}

		empty := doMonitorJSON(t, r, http.MethodGet, "/tables?name=no-such-table", "")
		if empty.Code != 0 {
			t.Fatalf("empty list code = %d msg=%s", empty.Code, empty.Message)
		}
		var emptyPage monitorPageData
		if err := json.Unmarshal(empty.Data, &emptyPage); err != nil {
			t.Fatal(err)
		}
		if emptyPage.Pagination.Total != 0 || len(emptyPage.List) != 0 {
			t.Fatalf("无匹配时列表应为空: %+v", emptyPage)
		}
	})

	t.Run("legacy GetTableDetail", func(t *testing.T) {
		ok := doMonitorJSON(t, r, http.MethodGet, "/tables/monitor_items", "")
		if ok.Code != 0 {
			t.Fatalf("code = %d msg=%s", ok.Code, ok.Message)
		}
		var detail TableDetail
		if err := json.Unmarshal(ok.Data, &detail); err != nil {
			t.Fatal(err)
		}
		if detail.Name != "monitor_items" || len(detail.Columns) != 3 {
			t.Fatalf("legacy detail 不正确: %+v", detail)
		}

		missing := doMonitorJSON(t, r, http.MethodGet, "/tables/missing_table", "")
		if missing.Code != 40400 || missing.Message != "表不存在" {
			t.Fatalf("缺失表响应不正确: %+v", missing)
		}

		invalid := doMonitorJSON(t, r, http.MethodGet, "/tables/bad%2Fname", "")
		if invalid.Code != 40001 || invalid.Message != "非法的表名" {
			t.Fatalf("非法表名响应不正确: %+v", invalid)
		}
	})

	t.Run("postgres branch errors without real connection", func(t *testing.T) {
		restore := withPostgresType(t)
		defer restore()

		ov := doMonitorJSON(t, r, http.MethodPost, "/v1/db-monitors/overview", `{"data":{}}`)
		if ov.Code != 50000 || ov.Message != "服务器内部错误" {
			t.Fatalf("overview 内部错误响应不正确: %+v", ov)
		}
		listV1 := doMonitorJSON(t, r, http.MethodPost, "/v1/db-monitors/listTables", `{"data":{},"meta":{"name":"monitor"}}`)
		if listV1.Code != 50000 || listV1.Message != "服务器内部错误" {
			t.Fatalf("listTablesV1 内部错误响应不正确: %+v", listV1)
		}
		getV1 := doMonitorJSON(t, r, http.MethodPost, "/v1/db-monitors/getTable", `{"data":{"name":"monitor_items"}}`)
		if getV1.Code != 50000 || getV1.Message != "服务器内部错误" {
			t.Fatalf("getTableV1 内部错误响应不正确: %+v", getV1)
		}
		legacyList := doMonitorJSON(t, r, http.MethodGet, "/tables?name=monitor", "")
		if legacyList.Code != 50000 || legacyList.Message != "服务器内部错误" {
			t.Fatalf("legacy list 内部错误响应不正确: %+v", legacyList)
		}
		legacyDetail := doMonitorJSON(t, r, http.MethodGet, "/tables/monitor_items", "")
		if legacyDetail.Code != 50000 || legacyDetail.Message != "服务器内部错误" {
			t.Fatalf("legacy detail 内部错误响应不正确: %+v", legacyDetail)
		}
	})
}

func TestDBMonitorSortAndStatsHelpers(t *testing.T) {
	setupMonitorSQLite(t)

	tables := []TableStat{
		{Name: "b", Rows: 2, TableBytes: 5, IndexBytes: 2, TotalBytes: 7, IndexCount: 1},
		{Name: "a", Rows: 2, TableBytes: 5, IndexBytes: 3, TotalBytes: 8, IndexCount: 2},
		{Name: "c", Rows: 4, TableBytes: 9, IndexBytes: 1, TotalBytes: 10, IndexCount: 0},
	}

	cases := []struct {
		key, order     string
		wantFirst      string
		wantLastName   string
		wantSecondName string
	}{
		{key: "table_bytes", order: "desc", wantFirst: "c", wantSecondName: "a", wantLastName: "b"},
		{key: "index_bytes", order: "desc", wantFirst: "a", wantSecondName: "b", wantLastName: "c"},
		{key: "index_count", order: "asc", wantFirst: "c", wantSecondName: "b", wantLastName: "a"},
		{key: "total_bytes", order: "asc", wantFirst: "b", wantSecondName: "a", wantLastName: "c"},
		{key: "unknown", order: "asc", wantFirst: "a", wantSecondName: "b", wantLastName: "c"},
	}
	for _, tc := range cases {
		cp := append([]TableStat(nil), tables...)
		sortTables(cp, tc.key, tc.order)
		if cp[0].Name != tc.wantFirst || cp[1].Name != tc.wantSecondName || cp[2].Name != tc.wantLastName {
			t.Fatalf("sortTables(%q,%q) 顺序不正确: %+v", tc.key, tc.order, cp)
		}
	}

	items, total, err := ListTableStats("", "", "", pagination.Query{Page: 100, PageSize: 10})
	if err != nil {
		t.Fatalf("ListTableStats: %v", err)
	}
	if total < 3 || len(items) != 0 {
		t.Fatalf("越界分页应返回空列表但保留 total: total=%d items=%+v", total, items)
	}

	items, total, err = ListTableStats("no-such-table", "rows", "desc", pagination.Query{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("ListTableStats: %v", err)
	}
	if total != 0 || len(items) != 0 {
		t.Fatalf("过滤无匹配应返回空: total=%d items=%+v", total, items)
	}
}

func TestDBMonitorSQLiteErrorBranches(t *testing.T) {
	db := setupMonitorSQLite(t)
	cfg := config.GetConfig()
	prev := cfg.Database
	cfg.Database.Path = filepath.Join(t.TempDir(), "missing.db")
	defer func() { cfg.Database = prev }()

	if sz := sqliteDBFileSize(); sz != 0 {
		t.Fatalf("文件不存在时大小应为 0，得到 %d", sz)
	}

	tables, _, err := ListTableStats("", "", "", pagination.Query{Page: 1, PageSize: 10})
	if err != nil || len(tables) == 0 {
		t.Fatalf("ListTableStats 应成功: tables=%+v err=%v", tables, err)
	}

	// 关闭底层连接，覆盖 sqlite 查询失败的错误分支。
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := Overview(); err == nil {
		t.Fatalf("数据库关闭后 Overview 应返回错误")
	}
	if _, _, err := ListTableStats("", "", "", pagination.Query{Page: 1, PageSize: 10}); err == nil {
		t.Fatalf("数据库关闭后 ListTableStats 应返回错误")
	}
	if _, err := TableDetailOf("monitor_items"); err == nil || errors.Is(err, ErrTableNotFound) {
		t.Fatalf("数据库关闭后 TableDetailOf 应返回底层错误，得到 %v", err)
	}
}
