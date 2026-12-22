package web_test

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"chaos-go/internal/framework/web"
)

func TestRouterPathParamAndQuery(t *testing.T) {
	r := web.NewRouter()
	r.GET("/hello/:name", func(c *web.Context) {
		c.JSON(http.StatusOK, map[string]string{
			"name": c.Param("name"),
			"q":    c.Query("q"),
		})
	})

	req := httptest.NewRequest(http.MethodGet, "/hello/world?q=42", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"name":"world"`) || !strings.Contains(body, `"q":"42"`) {
		t.Fatalf("unexpected body: %s", body)
	}
}

func TestRouterGzip(t *testing.T) {
	r := web.NewRouter()
	payload := strings.Repeat("chaos-gzip-", 100)
	r.GET("/data", func(c *web.Context) {
		c.Data(http.StatusOK, "application/json; charset=utf-8", []byte(payload))
	})

	// 开启 gzip
	req := httptest.NewRequest(http.MethodGet, "/data", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", rec.Header().Get("Content-Encoding"))
	}
	gr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	body, err := io.ReadAll(gr)
	if err != nil {
		t.Fatalf("read gzip body: %v", err)
	}
	_ = gr.Close()
	if string(body) != payload {
		t.Fatalf("解压内容不一致")
	}

	// 不开启 gzip
	req2 := httptest.NewRequest(http.MethodGet, "/data", nil)
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	if rec2.Header().Get("Content-Encoding") != "" {
		t.Fatalf("未带 Accept-Encoding 不应压缩")
	}
	if rec2.Body.String() != payload {
		t.Fatalf("未压缩内容不一致")
	}
}
