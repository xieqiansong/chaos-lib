package router_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"chaos-go/internal/framework/router"
)

func testFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":    {Data: []byte("<html>chaos</html>")},
		"assets/app.js": {Data: []byte("console.log('chaos')")},
		"favicon.svg":   {Data: []byte("<svg/>")},
	}
}

func TestSetupRouterStaticHeadersAndSPA(t *testing.T) {
	h := router.SetupRouter(testFS())

	// 带 hash 的静态资源：长缓存
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("assets status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Fatalf("assets Content-Type = %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("assets Cache-Control = %q, want immutable", cc)
	}

	// favicon：短缓存
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/favicon.svg", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") == "" {
		t.Fatalf("favicon status=%d cache=%q", rec.Code, rec.Header().Get("Cache-Control"))
	}

	// SPA 回退 index.html：no-cache
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/some/spa/path", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "chaos") {
		t.Fatalf("spa fallback status=%d body=%q", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("index Cache-Control = %q, want no-cache", cc)
	}

	// 未匹配 API 路径：404
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/not-exist", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("/api 未匹配应返回 404，得到 %d", rec.Code)
	}
}
