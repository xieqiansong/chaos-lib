package httpx_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"chaos-go/internal/framework/httpx"
	"chaos-go/internal/framework/web"
)

func TestMapErrorHidesInternalDetail(t *testing.T) {
	sentinel := errors.New("验证参数错误")
	r := web.NewRouter()
	r.GET("/internal", func(c *web.Context) {
		httpx.MapError(c, errors.New("pq: duplicate key value violates unique constraint"), nil)
	})
	r.GET("/bad", func(c *web.Context) {
		httpx.MapError(c, sentinel, nil, http.StatusBadRequest)
	})
	r.GET("/rule", func(c *web.Context) {
		httpx.MapError(c, sentinel, []httpx.ErrRule{{Err: sentinel, Status: http.StatusNotFound, Msg: "记录不存在"}})
	})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/internal", nil))
	var got map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if int(got["code"].(float64)) != 50000 || got["message"] != "服务器内部错误" {
		t.Fatalf("500 响应应隐藏内部细节，得到 %s", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/bad", nil))
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if int(got["code"].(float64)) != 40001 || got["message"] != "验证参数错误" {
		t.Fatalf("4xx fallback 应保留错误文案，得到 %s", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/rule", nil))
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if int(got["code"].(float64)) != 40400 || got["message"] != "记录不存在" {
		t.Fatalf("规则映射结果不正确，得到 %s", rec.Body.String())
	}
}
