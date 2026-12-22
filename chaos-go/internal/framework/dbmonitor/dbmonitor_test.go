package dbmonitor

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"chaos-go/internal/framework/pagination"
	"chaos-go/internal/framework/testutil"
)

func TestValidTableNameAndFilters(t *testing.T) {
	if validTableName("") || validTableName("a/b") || validTableName("a\x00b") || validTableName("a\nb") {
		t.Fatalf("非法表名应被拒绝")
	}
	if !validTableName("users") || !validTableName("a-b_1") {
		t.Fatalf("合法表名不应被拒绝")
	}

	tables := []TableStat{
		{Name: "beta", Rows: 2},
		{Name: "alpha", Rows: 1},
		{Name: "gamma", Rows: 2},
	}
	if got := filterTables(tables, "  "); len(got) != 3 {
		t.Fatalf("空过滤应返回全部")
	}
	if got := filterTables(tables, "ET"); len(got) != 1 || got[0].Name != "beta" {
		t.Fatalf("名称过滤不正确: %+v", got)
	}

	cp := append([]TableStat(nil), tables...)
	sortTables(cp, "rows", "desc")
	// rows=2 的 beta/gamma 按名称升序，随后是 rows=1 的 alpha
	if cp[0].Name != "beta" || cp[1].Name != "gamma" || cp[2].Name != "alpha" {
		t.Fatalf("rows desc 排序不正确: %+v", cp)
	}
	cp = append([]TableStat(nil), tables...)
	sortTables(cp, "unknown", "desc")
	if cp[0].Name != "gamma" || cp[1].Name != "beta" || cp[2].Name != "alpha" {
		t.Fatalf("默认按名称 desc 排序不正确: %+v", cp)
	}
	cp = append([]TableStat(nil), tables...)
	sortTables(cp, "total_bytes", "asc")
	if cp[0].Name != "alpha" {
		t.Fatalf("total_bytes asc 排序（并列按名称）不正确: %+v", cp)
	}
}

func TestDBMonitorSQLiteOverviewAndDetail(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("db:\n  type: sqlite\n  path: \"monitor-test.db\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CONFIG_FILE", cfgPath)

	db := testutil.NewTestDB(t)
	if !isSQLite() {
		t.Fatalf("测试应运行在 sqlite 配置分支")
	}
	if err := db.Exec("CREATE TABLE monitor_items (id INTEGER PRIMARY KEY, name TEXT NOT NULL, price INTEGER)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE INDEX idx_monitor_name ON monitor_items(name)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO monitor_items (name, price) VALUES ('a', 1), ('b', 2)").Error; err != nil {
		t.Fatal(err)
	}

	ov, err := Overview()
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	if ov.DbType != "sqlite" || ov.Version == "" || ov.TableCount < 1 || ov.TotalRows < 2 {
		t.Fatalf("overview 不正确: %+v", ov)
	}

	items, total, err := ListTableStats("monitor", "rows", "desc", pagination.Query{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("ListTableStats: %v", err)
	}
	if total < 1 || len(items) < 1 || items[0].Name != "monitor_items" || items[0].Rows != 2 {
		t.Fatalf("ListTableStats 结果不正确: total=%d items=%+v", total, items)
	}

	detail, err := TableDetailOf("monitor_items")
	if err != nil {
		t.Fatalf("TableDetailOf: %v", err)
	}
	if detail.Name != "monitor_items" || len(detail.Columns) != 3 || len(detail.Indexes) < 1 || detail.IndexCount != len(detail.Indexes) || detail.Rows != 2 {
		t.Fatalf("TableDetail 不正确: %+v", detail)
	}
	if _, err := TableDetailOf("missing_table"); !errors.Is(err, ErrTableNotFound) {
		t.Fatalf("缺失表应返回 ErrTableNotFound: %v", err)
	}
	if _, err := TableDetailOf("bad/name"); !errors.Is(err, ErrInvalidTableName) {
		t.Fatalf("非法表名应返回 ErrInvalidTableName: %v", err)
	}
}
