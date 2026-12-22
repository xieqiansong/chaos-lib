package web_test

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"chaos-go/internal/framework/web"
)

type webPayload struct {
	Name string `json:"name"`
}

func doRequest(t *testing.T, h http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeJSONMap(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response: %v body=%s", err, rec.Body.String())
	}
	return out
}

func TestContextQueryParamDefaultHeader(t *testing.T) {
	r := web.NewRouter()
	r.GET("/hello/:name", func(c *web.Context) {
		c.JSON(http.StatusOK, map[string]string{
			"param":         c.Param("name"),
			"query":         c.Query("q"),
			"default":       c.DefaultQuery("q", "def"),
			"missing":       c.DefaultQuery("missing", "fallback"),
			"empty":         c.DefaultQuery("empty", "empty-default"),
			"header":        c.GetHeader("x-req"),
			"missingHeader": c.GetHeader("X-None"),
		})
	})
	r.GET("/header", func(c *web.Context) {
		c.Header("X-Custom", "v")
		c.String(http.StatusCreated, "hi %s %d", "there", 7)
	})
	r.GET("/data-empty", func(c *web.Context) {
		c.Data(http.StatusAccepted, "", []byte("rawbody"))
	})

	rec := doRequest(t, r, http.MethodGet, "/hello/world?q=42&empty=", "", map[string]string{"X-Req": "req-val"})
	got := decodeJSONMap(t, rec)
	if got["param"] != "world" || got["query"] != "42" || got["default"] != "42" {
		t.Fatalf("param/query/default 不正确: %v", got)
	}
	if got["missing"] != "fallback" || got["empty"] != "empty-default" {
		t.Fatalf("DefaultQuery 空值应回退默认: %v", got)
	}
	if got["header"] != "req-val" || got["missingHeader"] != "" {
		t.Fatalf("GetHeader 不正确: %v", got)
	}

	rec = doRequest(t, r, http.MethodGet, "/header", "", nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", rec.Code)
	}
	if rec.Header().Get("X-Custom") != "v" {
		t.Fatalf("X-Custom = %q", rec.Header().Get("X-Custom"))
	}
	if rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatalf("Content-Type = %q", rec.Header().Get("Content-Type"))
	}
	if rec.Body.String() != "hi there 7" {
		t.Fatalf("body = %q", rec.Body.String())
	}

	rec = doRequest(t, r, http.MethodGet, "/data-empty", "", nil)
	if rec.Code != http.StatusAccepted || rec.Body.String() != "rawbody" {
		t.Fatalf("Data empty contentType 响应不正确: code=%d body=%q", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "" {
		t.Fatalf("Data 未指定 contentType 不应设置 Content-Type，得到 %q", ct)
	}
}

func TestContextPostFormAndBindJSON(t *testing.T) {
	r := web.NewRouter()
	r.POST("/form", func(c *web.Context) {
		c.JSON(http.StatusOK, map[string]string{
			"a":       c.PostForm("a"),
			"b":       c.PostForm("b"),
			"missing": c.PostForm("missing"),
		})
	})
	r.POST("/bind", func(c *web.Context) {
		var p webPayload
		err := c.ShouldBindJSON(&p)
		c.JSON(http.StatusOK, map[string]any{"name": p.Name, "err": errString(err)})
	})
	r.POST("/bind2", func(c *web.Context) {
		var p webPayload
		err := c.BindJSON(&p)
		c.JSON(http.StatusOK, map[string]any{"name": p.Name, "err": errString(err)})
	})

	rec := doRequest(t, r, http.MethodPost, "/form", "a=1&b=2&a=3", map[string]string{
		"Content-Type": "application/x-www-form-urlencoded",
	})
	got := decodeJSONMap(t, rec)
	if got["a"] != "1" || got["b"] != "2" || got["missing"] != "" {
		t.Fatalf("PostForm 不正确: %v", got)
	}

	for _, path := range []string{"/bind", "/bind2"} {
		rec = doRequest(t, r, http.MethodPost, path, `{"name":"bound"}`, map[string]string{"Content-Type": "application/json"})
		got = decodeJSONMap(t, rec)
		if got["name"] != "bound" || got["err"] != "" {
			t.Fatalf("%s 绑定成功结果不正确: %v", path, got)
		}

		rec = doRequest(t, r, http.MethodPost, path, `{bad`, map[string]string{"Content-Type": "application/json"})
		got = decodeJSONMap(t, rec)
		if got["name"] != "" || got["err"] == "" {
			t.Fatalf("%s 绑定非法 JSON 应返回错误: %v", path, got)
		}
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestContextStateErrorsAbort(t *testing.T) {
	r := web.NewRouter()
	r.GET("/state", func(c *web.Context) {
		_, missingOK := c.Get("missing")
		c.Set("k", "v")
		v, ok := c.Get("k")
		must := c.MustGet("k")
		c.JSON(http.StatusOK, map[string]any{
			"missingOK": missingOK,
			"getOK":     ok,
			"value":     v,
			"must":      must,
		})
	})
	r.GET("/panic", func(c *web.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				c.JSON(http.StatusInternalServerError, map[string]string{"panic": fmt.Sprint(rec)})
			}
		}()
		_ = c.MustGet("nope")
	})
	r.GET("/errors", func(c *web.Context) {
		before := len(c.Errors())
		c.Error(nil)
		c.Error(errors.New("e1"))
		c.Error(errors.New("e2"))
		errs := c.Errors()
		msgs := make([]string, 0, len(errs))
		for _, e := range errs {
			msgs = append(msgs, e.Error())
		}
		c.JSON(http.StatusOK, map[string]any{"before": before, "count": len(errs), "msgs": msgs})
	})

	rec := doRequest(t, r, http.MethodGet, "/state", "", nil)
	got := decodeJSONMap(t, rec)
	if got["missingOK"] != false || got["getOK"] != true || got["value"] != "v" || got["must"] != "v" {
		t.Fatalf("Set/Get/MustGet 结果不正确: %v", got)
	}

	rec = doRequest(t, r, http.MethodGet, "/panic", "", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("panic status = %d", rec.Code)
	}
	got = decodeJSONMap(t, rec)
	if msg, _ := got["panic"].(string); !strings.Contains(msg, `web: context missing key "nope"`) {
		t.Fatalf("MustGet panic 信息不正确: %q", msg)
	}

	rec = doRequest(t, r, http.MethodGet, "/errors", "", nil)
	got = decodeJSONMap(t, rec)
	if got["before"] != float64(0) || got["count"] != float64(2) {
		t.Fatalf("Errors 数量不正确: %v", got)
	}
	msgs, _ := got["msgs"].([]any)
	if len(msgs) != 2 || msgs[0] != "e1" || msgs[1] != "e2" {
		t.Fatalf("Errors 内容不正确: %v", got)
	}

	var ran []string
	r2 := web.NewRouter()
	r2.GET("/abort", func(c *web.Context) {
		ran = append(ran, "first")
		c.Abort()
	}, func(c *web.Context) {
		ran = append(ran, "second")
		c.JSON(http.StatusOK, map[string]string{"bad": "true"})
	})
	_ = doRequest(t, r2, http.MethodGet, "/abort", "", nil)
	if len(ran) != 1 || ran[0] != "first" {
		t.Fatalf("Abort 后 handler 不应继续执行: %v", ran)
	}
}

func TestContextStatusAndResponseWriter(t *testing.T) {
	var (
		statusVal   int
		writtenVal  bool
		statusAt0   int
		writtenAt0  bool
		sizeAt0     int
		finalStatus int
		finalSize   int
		finalWrite  bool
		stored      bool
	)

	r := web.NewRouter()
	r.GET("/status", func(c *web.Context) {
		c.Status(http.StatusAccepted)
		statusVal = c.Writer.Status()
		writtenVal = c.Writer.Written()
		_, _ = c.Writer.WriteString("ok")
	})
	r.GET("/dup", func(c *web.Context) {
		statusAt0 = c.Writer.Status()
		writtenAt0 = c.Writer.Written()
		sizeAt0 = c.Writer.Size()
		c.Status(http.StatusCreated)
		c.Status(http.StatusAccepted)
		_, _ = c.Writer.WriteString("abc")
		c.Status(http.StatusInternalServerError)
		finalStatus = c.Writer.Status()
		finalSize = c.Writer.Size()
		finalWrite = c.Writer.Written()
	})
	r.GET("/implicit", func(c *web.Context) {
		n, err := c.Writer.Write([]byte("hello"))
		if err != nil {
			t.Errorf("Write 失败: %v", err)
		}
		stored = n == 5
		statusVal = c.Writer.Status()
		finalSize = c.Writer.Size()
		c.Writer.WriteHeader(http.StatusInternalServerError)
	})

	rec := doRequest(t, r, http.MethodGet, "/status", "", nil)
	if rec.Code != http.StatusAccepted || rec.Body.String() != "ok" {
		t.Fatalf("Status 响应不正确: code=%d body=%q", rec.Code, rec.Body.String())
	}
	if statusVal != http.StatusAccepted || !writtenVal {
		t.Fatalf("Writer 状态不正确: status=%d written=%v", statusVal, writtenVal)
	}

	rec = doRequest(t, r, http.MethodGet, "/dup", "", nil)
	if rec.Code != http.StatusCreated || rec.Body.String() != "abc" {
		t.Fatalf("重复 WriteHeader 响应不正确: code=%d body=%q", rec.Code, rec.Body.String())
	}
	if statusAt0 != 0 || writtenAt0 || sizeAt0 != 0 {
		t.Fatalf("未写响应前 Writer 应为空: status=%d written=%v size=%d", statusAt0, writtenAt0, sizeAt0)
	}
	if finalStatus != http.StatusCreated || finalSize != 3 || !finalWrite {
		t.Fatalf("重复 WriteHeader 后续状态不正确: status=%d size=%d written=%v", finalStatus, finalSize, finalWrite)
	}

	rec = doRequest(t, r, http.MethodGet, "/implicit", "", nil)
	if rec.Code != http.StatusOK || rec.Body.String() != "hello" {
		t.Fatalf("隐式 WriteHeader 响应不正确: code=%d body=%q", rec.Code, rec.Body.String())
	}
	if !stored || statusVal != http.StatusOK || finalSize != 5 {
		t.Fatalf("Write 返回/状态不正确: stored=%v status=%d size=%d", stored, statusVal, finalSize)
	}

	r.GET("/flush", func(c *web.Context) {
		_, _ = c.Writer.WriteString("data")
		c.Writer.Flush()
	})
	rec = doRequest(t, r, http.MethodGet, "/flush", "", nil)
	if rec.Body.String() != "data" || !rec.Flushed {
		t.Fatalf("Flush 未生效: body=%q flushed=%v", rec.Body.String(), rec.Flushed)
	}

	var unwrapped http.ResponseWriter
	r.GET("/unwrap", func(c *web.Context) {
		unwrapped = c.Writer.Unwrap()
		_, _ = c.Writer.WriteString("ok")
	})
	rec = doRequest(t, r, http.MethodGet, "/unwrap", "", nil)
	if unwrapped != rec {
		t.Fatalf("Unwrap 应返回原始 ResponseWriter")
	}
}

func decompressGzip(t *testing.T, body io.Reader) string {
	t.Helper()
	gr, err := gzip.NewReader(body)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	defer func() { _ = gr.Close() }()
	b, err := io.ReadAll(gr)
	if err != nil {
		t.Fatalf("read gzip body: %v", err)
	}
	return string(b)
}

func TestGzipContentTypeBoundaries(t *testing.T) {
	payload := strings.Repeat("payload-", 20)
	skipTypes := []string{
		"image/png",
		"video/mp4",
		"audio/mpeg",
		"application/zip",
		"application/gzip",
		"application/x-brotli",
	}
	for _, ct := range skipTypes {
		t.Run("skip "+ct, func(t *testing.T) {
			r := web.NewRouter()
			r.GET("/data", func(c *web.Context) {
				c.Data(http.StatusOK, ct, []byte(payload))
			})
			rec := doRequest(t, r, http.MethodGet, "/data", "", map[string]string{"Accept-Encoding": "gzip"})
			if rec.Header().Get("Content-Encoding") != "" {
				t.Fatalf("%s 不应压缩，Content-Encoding=%q", ct, rec.Header().Get("Content-Encoding"))
			}
			if rec.Body.String() != payload {
				t.Fatalf("%s body 不一致", ct)
			}
		})
	}

	compressTypes := []string{
		"application/json",
		"text/html; charset=utf-8",
		"application/octet-stream",
		"",
	}
	for _, ct := range compressTypes {
		name := ct
		if name == "" {
			name = "empty"
		}
		t.Run("compress "+name, func(t *testing.T) {
			r := web.NewRouter()
			r.GET("/data", func(c *web.Context) {
				c.Data(http.StatusOK, ct, []byte(payload))
			})
			rec := doRequest(t, r, http.MethodGet, "/data", "", map[string]string{"Accept-Encoding": "gzip"})
			if rec.Header().Get("Content-Encoding") != "gzip" {
				t.Fatalf("%s 应压缩，Content-Encoding=%q", name, rec.Header().Get("Content-Encoding"))
			}
			if got := decompressGzip(t, rec.Body); got != payload {
				t.Fatalf("%s 解压内容不一致", name)
			}
		})
	}
}

func TestGzipDisableHeadAndFlush(t *testing.T) {
	payload := strings.Repeat("head-gzip-", 20)

	t.Run("disabled", func(t *testing.T) {
		r := web.NewRouter()
		r.EnableGzip(false)
		r.GET("/data", func(c *web.Context) {
			c.Data(http.StatusOK, "application/json", []byte(payload))
		})
		rec := doRequest(t, r, http.MethodGet, "/data", "", map[string]string{"Accept-Encoding": "gzip"})
		if rec.Header().Get("Content-Encoding") != "" || rec.Body.String() != payload {
			t.Fatalf("禁用 gzip 后不应压缩: encoding=%q body=%q", rec.Header().Get("Content-Encoding"), rec.Body.String())
		}
	})

	t.Run("head", func(t *testing.T) {
		r := web.NewRouter()
		r.GET("/ping", func(c *web.Context) {
			c.Data(http.StatusOK, "application/json", []byte(payload))
		})
		rec := doRequest(t, r, http.MethodHead, "/ping", "", map[string]string{"Accept-Encoding": "gzip"})
		if rec.Code != http.StatusOK {
			t.Fatalf("HEAD status = %d, want 200", rec.Code)
		}
		if rec.Header().Get("Content-Encoding") != "gzip" {
			t.Fatalf("HEAD 请求当前实现仍会压缩: encoding=%q", rec.Header().Get("Content-Encoding"))
		}
		if got := decompressGzip(t, rec.Body); got != payload {
			t.Fatalf("HEAD 压缩内容不一致")
		}
	})

	t.Run("flush compressed", func(t *testing.T) {
		r := web.NewRouter()
		r.GET("/flush", func(c *web.Context) {
			_, _ = c.Writer.WriteString(payload)
			c.Writer.Flush()
		})
		rec := doRequest(t, r, http.MethodGet, "/flush", "", map[string]string{"Accept-Encoding": "gzip"})
		if rec.Header().Get("Content-Encoding") != "gzip" || !rec.Flushed {
			t.Fatalf("gzip Flush 不正确: encoding=%q flushed=%v", rec.Header().Get("Content-Encoding"), rec.Flushed)
		}
		if got := decompressGzip(t, rec.Body); got != payload {
			t.Fatalf("flush 解压内容不一致")
		}
	})

	t.Run("flush bypass", func(t *testing.T) {
		r := web.NewRouter()
		r.GET("/flush", func(c *web.Context) {
			c.Data(http.StatusOK, "image/png", []byte("img"))
			c.Writer.Flush()
		})
		rec := doRequest(t, r, http.MethodGet, "/flush", "", map[string]string{"Accept-Encoding": "gzip"})
		if rec.Header().Get("Content-Encoding") != "" || rec.Body.String() != "img" || !rec.Flushed {
			t.Fatalf("bypass Flush 不正确: encoding=%q body=%q flushed=%v", rec.Header().Get("Content-Encoding"), rec.Body.String(), rec.Flushed)
		}
	})
}

func TestRouterGroupMiddlewareOrderAndMethods(t *testing.T) {
	r := web.NewRouter()
	var order []string
	r.Use(
		func(c *web.Context) { order = append(order, "g1") },
		func(c *web.Context) { order = append(order, "g2") },
	)
	api := r.Group("/api")
	api.Use(func(c *web.Context) { order = append(order, "gm") })
	v1 := api.Group("/v1", func(c *web.Context) { order = append(order, "gm2") })

	v1.POST("/m", func(c *web.Context) {
		order = append(order, "h")
		c.JSON(http.StatusOK, map[string]string{"m": "POST"})
	})
	v1.PUT("/m", func(c *web.Context) { order = append(order, "h"); c.JSON(http.StatusOK, map[string]string{"m": "PUT"}) })
	v1.DELETE("/m", func(c *web.Context) {
		order = append(order, "h")
		c.JSON(http.StatusOK, map[string]string{"m": "DELETE"})
	})
	v1.PATCH("/m", func(c *web.Context) {
		order = append(order, "h")
		c.JSON(http.StatusOK, map[string]string{"m": "PATCH"})
	})
	api.GET("/g", func(c *web.Context) { order = append(order, "h"); c.JSON(http.StatusOK, map[string]string{"g": "ok"}) })

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		t.Run("nested "+method, func(t *testing.T) {
			order = nil
			rec := doRequest(t, r, method, "/api/v1/m", "", nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			got := decodeJSONMap(t, rec)
			if got["m"] != method {
				t.Fatalf("body = %v, want %s", got, method)
			}
			want := []string{"g1", "g2", "gm", "gm2", "h"}
			if strings.Join(order, ",") != strings.Join(want, ",") {
				t.Fatalf("middleware 顺序 = %v, want %v", order, want)
			}
		})
	}

	t.Run("group GET", func(t *testing.T) {
		order = nil
		rec := doRequest(t, r, http.MethodGet, "/api/g", "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		want := []string{"g1", "g2", "gm", "h"}
		if strings.Join(order, ",") != strings.Join(want, ",") {
			t.Fatalf("middleware 顺序 = %v, want %v", order, want)
		}
	})

	t.Run("router methods", func(t *testing.T) {
		r2 := web.NewRouter()
		handler := func(c *web.Context) { c.String(http.StatusOK, "%s", c.Request.Method) }
		r2.GET("/m", handler)
		r2.POST("/m", handler)
		r2.PUT("/m", handler)
		r2.DELETE("/m", handler)
		r2.PATCH("/m", handler)
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
			rec := doRequest(t, r2, method, "/m", "", nil)
			if rec.Code != http.StatusOK || rec.Body.String() != method {
				t.Fatalf("router %s 路由不正确: code=%d body=%q", method, rec.Code, rec.Body.String())
			}
		}
	})
}

func TestRouterMethodMismatchNoRouteAndWildcard(t *testing.T) {
	t.Run("method mismatch", func(t *testing.T) {
		r := web.NewRouter()
		r.POST("/only-post", func(c *web.Context) { c.String(http.StatusOK, "ok") })
		rec := doRequest(t, r, http.MethodGet, "/only-post", "", nil)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("方法不匹配 status = %d, want 405", rec.Code)
		}
		if allow := rec.Header().Get("Allow"); !strings.Contains(allow, http.MethodPost) {
			t.Fatalf("Allow = %q, 应包含 POST", allow)
		}
	})

	t.Run("NoRoute", func(t *testing.T) {
		r := web.NewRouter()
		r.Use(func(c *web.Context) {
			c.Header("X-Global", "1")
			c.Set("trace", "global")
		})
		r.GET("/exists", func(c *web.Context) { c.String(http.StatusOK, "exists") })
		r.NoRoute(func(c *web.Context) {
			trace, _ := c.Get("trace")
			c.Header("X-Route", "noroute")
			c.JSON(http.StatusNotFound, map[string]any{"trace": trace})
		})

		rec := doRequest(t, r, http.MethodGet, "/missing", "", nil)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("NoRoute status = %d, want 404", rec.Code)
		}
		if rec.Header().Get("X-Global") != "1" || rec.Header().Get("X-Route") != "noroute" {
			t.Fatalf("全局中间件/NoRoute header 不正确: %v", rec.Header())
		}
		got := decodeJSONMap(t, rec)
		if got["trace"] != "global" {
			t.Fatalf("NoRoute 应共享全局上下文: %v", got)
		}

		rec = doRequest(t, r, http.MethodGet, "/exists", "", nil)
		if rec.Code != http.StatusOK || rec.Body.String() != "exists" {
			t.Fatalf("精确路由应优先于 NoRoute: code=%d body=%q", rec.Code, rec.Body.String())
		}

		rec = doRequest(t, r, http.MethodPost, "/missing", "", nil)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("NoRoute 仅注册 GET，POST 应为 405，得到 %d", rec.Code)
		}
	})

	t.Run("wildcard path", func(t *testing.T) {
		r := web.NewRouter()
		r.GET("/files/*filepath", func(c *web.Context) {
			c.JSON(http.StatusOK, map[string]string{"path": c.Param("filepath")})
		})
		r.GET("/a/:x/b/:y", func(c *web.Context) {
			c.JSON(http.StatusOK, map[string]string{"x": c.Param("x"), "y": c.Param("y")})
		})
		rec := doRequest(t, r, http.MethodGet, "/files/a/b.txt", "", nil)
		if got := decodeJSONMap(t, rec); got["path"] != "a/b.txt" {
			t.Fatalf("wildcard param = %v, want a/b.txt", got["path"])
		}
		rec = doRequest(t, r, http.MethodGet, "/a/1/b/2", "", nil)
		got := decodeJSONMap(t, rec)
		if got["x"] != "1" || got["y"] != "2" {
			t.Fatalf("多路径参数不正确: %v", got)
		}
	})

	t.Run("default not found", func(t *testing.T) {
		r := web.NewRouter()
		r.GET("/known", func(c *web.Context) { c.String(http.StatusOK, "ok") })
		rec := doRequest(t, r, http.MethodGet, "/unknown", "", nil)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("未匹配路由 status = %d, want 404", rec.Code)
		}
	})
}

func TestContextClientIP(t *testing.T) {
	r := web.NewRouter()
	r.GET("/ip", func(c *web.Context) {
		c.JSON(http.StatusOK, map[string]string{"ip": c.ClientIP()})
	})

	cases := []struct {
		name       string
		remoteAddr string
		headers    map[string]string
		want       string
	}{
		{name: "remote addr", remoteAddr: "192.0.2.1:1234", want: "192.0.2.1"},
		{name: "forwarded first with spaces", remoteAddr: "192.0.2.1:1234", headers: map[string]string{"X-Forwarded-For": " 1.2.3.4 , 5.6.7.8"}, want: "1.2.3.4"},
		{name: "forwarded beats real ip", remoteAddr: "192.0.2.1:1234", headers: map[string]string{"X-Forwarded-For": "10.0.0.1", "X-Real-IP": "10.9.9.9"}, want: "10.0.0.1"},
		{name: "real ip", remoteAddr: "192.0.2.1:1234", headers: map[string]string{"X-Real-IP": " 10.1.2.3 "}, want: "10.1.2.3"},
		{name: "remote addr without port", remoteAddr: "192.168.1.5", want: "192.168.1.5"},
		{name: "ipv6 remote addr", remoteAddr: "[::1]:8080", want: "::1"},
		{name: "empty remote addr", remoteAddr: "", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/ip", nil)
			req.RemoteAddr = tc.remoteAddr
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if got := decodeJSONMap(t, rec)["ip"]; got != tc.want {
				t.Fatalf("ClientIP = %v, want %q", got, tc.want)
			}
		})
	}
}
