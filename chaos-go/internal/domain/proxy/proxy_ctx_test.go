package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
)

func TestProxyRepositoryHonorsCanceledContext(t *testing.T) {
	testutil.NewTestDB(t, &Bookmark{}, &BrowserHistory{}, &BrowserHistoryVisit{})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := queryBookmarkTree(ctx, ""); err == nil {
		t.Fatalf("已取消 ctx 的 queryBookmarkTree 应返回错误")
	}
	if err := replaceDeviceBookmarks(ctx, "dev", []Bookmark{{ID: "dev:1", Device: "dev", NodeID: "1"}}); err == nil {
		t.Fatalf("已取消 ctx 的 replaceDeviceBookmarks 应返回错误")
	}
	if err := upsertBrowserHistories(ctx, []BrowserHistory{{ID: "x", Url: "https://a"}}); err == nil {
		t.Fatalf("已取消 ctx 的 upsertBrowserHistories 应返回错误")
	}

	// 正常 ctx 可读写
	ok := context.Background()
	if err := replaceDeviceBookmarks(ok, "dev", []Bookmark{{ID: "dev:1", Device: "dev", NodeID: "1", Title: "root", IsFolder: true}}); err != nil {
		t.Fatalf("replaceDeviceBookmarks: %v", err)
	}
	flat, err := queryBookmarkTree(ok, "dev")
	if err != nil || len(flat) != 1 || flat[0].NodeID != "1" {
		t.Fatalf("queryBookmarkTree: %+v err=%v", flat, err)
	}
}

func TestBookmarkTreeHandlerUsesRequestContext(t *testing.T) {
	db := testutil.NewTestDB(t, &Bookmark{}, &BrowserHistory{}, &BrowserHistoryVisit{})
	if err := db.Create(&Bookmark{ID: "dev:1", Device: "dev", NodeID: "1", Title: "root", IsFolder: true}).Error; err != nil {
		t.Fatal(err)
	}

	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)

	body := []byte(`{"action":"getTree","data":{},"meta":{}}`)

	// 正常请求成功
	req := httptest.NewRequest(http.MethodPost, "/api/v1/proxy/bookmarks/getTree?device=dev", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	var okResp struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &okResp); err != nil || okResp.Code != 0 {
		t.Fatalf("正常请求应成功: %s err=%v", rec.Body.String(), err)
	}

	// 请求 ctx 取消后，handler 传给仓储的 ctx 应生效并返回统一 500
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/proxy/bookmarks/getTree?device=dev", bytes.NewReader(body))
	req2.Header.Set("Content-Type", "application/json")
	req2 = req2.WithContext(canceled)
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	var errResp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("decode canceled response: %s err=%v", rec2.Body.String(), err)
	}
	if errResp.Code != 50000 || errResp.Message != "服务器内部错误" {
		t.Fatalf("取消的请求 ctx 应让 handler 查询失败: %+v", errResp)
	}
}
