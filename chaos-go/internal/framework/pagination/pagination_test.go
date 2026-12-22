package pagination

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
)

type pageItem struct {
	ID   int `gorm:"primaryKey"`
	Name string
}

func (pageItem) TableName() string { return "page_items" }

func TestParseQuery(t *testing.T) {
	r := web.NewRouter()
	r.GET("/p", func(c *web.Context) {
		q := Parse(c)
		c.JSON(http.StatusOK, q)
	})

	cases := []struct {
		query string
		want  Query
	}{
		{"", Query{Page: DefaultPage, PageSize: DefaultPageSize}},
		{"?page=2&page_size=5", Query{Page: 2, PageSize: 5}},
		{"?page=0&page_size=0", Query{Page: DefaultPage, PageSize: DefaultPageSize}},
		{"?page=-1&page_size=-5", Query{Page: DefaultPage, PageSize: DefaultPageSize}},
		{"?page=abc&page_size=xyz", Query{Page: DefaultPage, PageSize: DefaultPageSize}},
		{"?page=3&page_size=99999", Query{Page: 3, PageSize: MaxPageSize}},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/p"+tc.query, nil))
		var got Query
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if got != tc.want {
			t.Fatalf("query=%q got %+v want %+v", tc.query, got, tc.want)
		}
	}
}

func TestOffsetAndNew(t *testing.T) {
	if got := (Query{Page: 3, PageSize: 10}).Offset(); got != 20 {
		t.Fatalf("Offset = %d, want 20", got)
	}
	page := New([]string{"a"}, 21, Query{Page: 2, PageSize: 10})
	if page.Pagination.Total != 21 || page.Pagination.TotalPages != 3 || page.Pagination.Page != 2 || page.Pagination.PageSize != 10 {
		t.Fatalf("Pagination 不正确: %+v", page.Pagination)
	}
	zero := New(nil, 0, Query{Page: 1, PageSize: 0})
	if zero.Pagination.TotalPages != 0 {
		t.Fatalf("PageSize=0 时 TotalPages 应为 0")
	}
}

func TestPaginateWithSQLite(t *testing.T) {
	db := testutil.NewTestDB(t, &pageItem{})
	for i := 0; i < 5; i++ {
		if err := db.Create(&pageItem{Name: fmt.Sprintf("n%d", i)}).Error; err != nil {
			t.Fatal(err)
		}
	}

	base := db.Model(&pageItem{}).Order("id ASC")
	var dest []pageItem
	total, err := Paginate(base, &dest, Query{Page: 2, PageSize: 2})
	if err != nil {
		t.Fatalf("Paginate: %v", err)
	}
	if total != 5 || len(dest) != 2 || dest[0].Name != "n2" || dest[1].Name != "n3" {
		t.Fatalf("分页结果不正确: total=%d dest=%+v", total, dest)
	}

	// 无 Model 的 Table 查询也应自动补 Model 进行 Count
	var dest2 []pageItem
	total2, err := Paginate(db.Table("page_items").Order("id ASC"), &dest2, Query{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("Paginate table: %v", err)
	}
	if total2 != 5 || len(dest2) != 5 {
		t.Fatalf("table 分页结果不正确: total=%d len=%d", total2, len(dest2))
	}
}
