package envelope_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/web"
)

func postJSON(t *testing.T, h http.Handler, path, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestMiddlewareParsesEnvelopeAndRestoresBody(t *testing.T) {
	r := web.NewRouter()
	g := r.Group("/api")
	g.Use(envelope.Middleware())

	var (
		boundName string
		bindErr   error
		meta      struct {
			Page    int    `json:"page"`
			Keyword string `json:"keyword"`
		}
		metaOK   bool
		action   string
		reqID    string
		metaMap  map[string]any
		gotID    int
		gotIDOK  bool
		rawBody  envelope.Request
		rawErr   error
		respCode int
	)
	g.POST("/echo/:id", func(c *web.Context) {
		var p echoPayload
		bindErr = envelope.Bind(c, &p)
		boundName = p.Name

		metaOK = envelope.GetMeta(c, &meta)
		action = envelope.GetAction(c)
		reqID = envelope.RequestID(c)
		metaMap = envelope.GetMetaMap(c)
		gotID, gotIDOK = envelope.ID(c)

		raw, err := io.ReadAll(c.Request.Body)
		rawErr = err
		if err == nil {
			_ = json.Unmarshal(raw, &rawBody)
		}
		c.JSON(http.StatusOK, map[string]string{"status": "ok"})
		respCode = c.Writer.Status()
	})

	body := `{"requestId":"req-1","action":"create","data":{"name":"wrapped","id":7},"meta":{"page":2,"keyword":"k"},"timestamp":123456}`
	rec := postJSON(t, r, "/api/echo/99", "application/json; charset=UTF-8", body)

	if rec.Code != http.StatusOK || respCode != http.StatusOK {
		t.Fatalf("status = %d/%d, want 200", rec.Code, respCode)
	}
	if bindErr != nil {
		t.Fatalf("Bind 失败: %v", bindErr)
	}
	if boundName != "wrapped" {
		t.Fatalf("bound name = %q, want wrapped", boundName)
	}
	if !metaOK || meta.Page != 2 || meta.Keyword != "k" {
		t.Fatalf("GetMeta 结果不正确: ok=%v meta=%+v", metaOK, meta)
	}
	if action != "create" {
		t.Fatalf("GetAction = %q, want create", action)
	}
	if reqID != "req-1" {
		t.Fatalf("RequestID = %q, want req-1", reqID)
	}
	if metaMap["keyword"] != "k" || metaMap["page"] != float64(2) {
		t.Fatalf("GetMetaMap = %#v", metaMap)
	}
	if !gotIDOK || gotID != 7 {
		t.Fatalf("ID = (%d, %v), want (7, true)（信封 data 优先于路径参数）", gotID, gotIDOK)
	}
	if rawErr != nil {
		t.Fatalf("读取恢复后的 body 失败: %v", rawErr)
	}
	if rawBody.RequestID != "req-1" || rawBody.Action != "create" || rawBody.Timestamp != 123456 {
		t.Fatalf("body 未完整恢复: %+v", rawBody)
	}
	if len(rawBody.Data) == 0 || len(rawBody.Meta) == 0 {
		t.Fatalf("raw data/meta 不应为空: %+v", rawBody)
	}
}

func TestMiddlewareFallbackBranches(t *testing.T) {
	r := web.NewRouter()
	g := r.Group("/api")
	g.Use(envelope.Middleware())

	type rawResult struct {
		Body      string `json:"body"`
		Action    string `json:"action"`
		MetaOK    bool   `json:"metaOK"`
		DataKey   bool   `json:"dataKey"`
		BodyError string `json:"bodyError"`
	}
	rawHandler := func(c *web.Context) {
		raw, err := io.ReadAll(c.Request.Body)
		var m metaPayload
		_, dataPresent := c.Get("envelope.data")
		out := rawResult{
			Body:    string(raw),
			Action:  envelope.GetAction(c),
			MetaOK:  envelope.GetMeta(c, &m),
			DataKey: dataPresent,
		}
		if err != nil {
			out.BodyError = err.Error()
		}
		c.JSON(http.StatusOK, out)
	}
	g.POST("/raw", rawHandler)
	g.GET("/raw", rawHandler)

	cases := []struct {
		name        string
		method      string
		contentType string
		body        string
		wantBody    string
		wantAction  string
		wantMetaOK  bool
		wantDataKey bool
	}{
		{
			name: "non-json content type", method: http.MethodPost, contentType: "text/plain",
			body: `{"action":"x","data":{"name":"n"},"meta":{"page":1}}`, wantBody: `{"action":"x","data":{"name":"n"},"meta":{"page":1}}`,
		},
		{
			name: "non-post method", method: http.MethodGet, contentType: "application/json",
			body: `{"action":"x","data":{"name":"n"},"meta":{"page":1}}`, wantBody: `{"action":"x","data":{"name":"n"},"meta":{"page":1}}`,
		},
		{
			name: "invalid json", method: http.MethodPost, contentType: "application/json",
			body: `{bad`, wantBody: `{bad`,
		},
		{
			name: "empty data skips envelope", method: http.MethodPost, contentType: "application/json",
			body: `{"action":"x","meta":{"page":1}}`, wantBody: `{"action":"x","meta":{"page":1}}`,
		},
		{
			name: "plain json body passes through", method: http.MethodPost, contentType: "application/json",
			body: `{"name":"plain"}`, wantBody: `{"name":"plain"}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "/api/raw", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", tc.contentType)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			var got rawResult
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode: %v body=%s", err, rec.Body.String())
			}
			if got.Body != tc.wantBody {
				t.Fatalf("body = %q, want %q", got.Body, tc.wantBody)
			}
			if got.Action != tc.wantAction || got.MetaOK != tc.wantMetaOK || got.DataKey != tc.wantDataKey {
				t.Fatalf("middleware 不应设置信封上下文: %+v", got)
			}
		})
	}

	t.Run("body read error skipped", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/raw", iotest.ErrReader(errors.New("boom")))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		var got rawResult
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v body=%s", err, rec.Body.String())
		}
		if got.Body != "" || got.BodyError == "" {
			t.Fatalf("读取 body 错误时应透传: %+v", got)
		}
		if got.Action != "" || got.DataKey {
			t.Fatalf("读取 body 失败不应设置信封上下文: %+v", got)
		}
	})
}

type metaPayload struct {
	Page    int    `json:"page"`
	Keyword string `json:"keyword"`
}

func TestBindEnvelopeErrorsAndRawFallback(t *testing.T) {
	r := web.NewRouter()

	type bindResult struct {
		Name    string `json:"name"`
		BindErr bool   `json:"bindErr"`
	}

	r.POST("/plain", func(c *web.Context) {
		var p echoPayload
		err := envelope.Bind(c, &p)
		c.JSON(http.StatusOK, bindResult{Name: p.Name, BindErr: err != nil})
	})
	r.POST("/bad-data", func(c *web.Context) {
		c.Set("envelope.data", json.RawMessage(`{"name":`))
		var p echoPayload
		err := envelope.Bind(c, &p)
		c.JSON(http.StatusOK, bindResult{Name: p.Name, BindErr: err != nil})
	})
	r.POST("/wrong-type", func(c *web.Context) {
		c.Set("envelope.data", "not-raw")
		var p echoPayload
		err := envelope.Bind(c, &p)
		c.JSON(http.StatusOK, bindResult{Name: p.Name, BindErr: err != nil})
	})
	r.POST("/empty-raw", func(c *web.Context) {
		c.Set("envelope.data", json.RawMessage{})
		var p echoPayload
		err := envelope.Bind(c, &p)
		c.JSON(http.StatusOK, bindResult{Name: p.Name, BindErr: err != nil})
	})

	cases := []struct {
		name     string
		path     string
		body     string
		wantName string
		wantErr  bool
	}{
		{"plain", "/plain", `{"name":"raw"}`, "raw", false},
		{"plain invalid", "/plain", `{bad`, "", true},
		{"envelope raw invalid", "/bad-data", `{}`, "", true},
		{"wrong ctx type falls back body", "/wrong-type", `{"name":"fallback"}`, "fallback", false},
		{"empty raw falls back body", "/empty-raw", `{"name":"fallback"}`, "fallback", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := postJSON(t, r, tc.path, "application/json", tc.body)
			var got bindResult
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode: %v body=%s", err, rec.Body.String())
			}
			if got.Name != tc.wantName || got.BindErr != tc.wantErr {
				t.Fatalf("got %+v, want name=%q err=%v", got, tc.wantName, tc.wantErr)
			}
		})
	}
}

func TestIDVariants(t *testing.T) {
	r := web.NewRouter()
	g := r.Group("/api")
	g.Use(envelope.Middleware())

	type idResult struct {
		ID int  `json:"id"`
		OK bool `json:"ok"`
	}
	g.POST("/items/:id", func(c *web.Context) {
		id, ok := envelope.ID(c)
		c.JSON(http.StatusOK, idResult{ID: id, OK: ok})
	})
	g.POST("/no-param", func(c *web.Context) {
		id, ok := envelope.ID(c)
		c.JSON(http.StatusOK, idResult{ID: id, OK: ok})
	})
	r.POST("/direct", func(c *web.Context) {
		c.Set("envelope.data", "not-raw")
		id, ok := envelope.ID(c)
		c.JSON(http.StatusOK, idResult{ID: id, OK: ok})
	})

	cases := []struct {
		name   string
		path   string
		body   string
		wantID int
		wantOK bool
	}{
		{"numeric data id wins", "/api/items/99", `{"data":{"id":42}}`, 42, true},
		{"string id falls back path", "/api/items/7", `{"data":{"id":"42"}}`, 7, true},
		{"zero id falls back path", "/api/items/9", `{"data":{"id":0}}`, 9, true},
		{"missing id falls back path", "/api/items/9", `{"data":{}}`, 9, true},
		{"invalid path param", "/api/items/abc", `{"data":{}}`, 0, false},
		{"invalid string id and path", "/api/items/abc", `{"data":{"id":"x"}}`, 0, false},
		{"no data no param", "/api/no-param", `{"data":{}}`, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := postJSON(t, r, tc.path, "application/json", tc.body)
			var got idResult
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode: %v body=%s", err, rec.Body.String())
			}
			if got.ID != tc.wantID || got.OK != tc.wantOK {
				t.Fatalf("got %+v, want id=%d ok=%v", got, tc.wantID, tc.wantOK)
			}
		})
	}

	t.Run("wrong ctx data type", func(t *testing.T) {
		rec := postJSON(t, r, "/direct", "application/json", `{}`)
		var got idResult
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v body=%s", err, rec.Body.String())
		}
		if got.ID != 0 || got.OK {
			t.Fatalf("got %+v, want zero", got)
		}
	})
}

func TestMetaAccessorsAndAction(t *testing.T) {
	r := web.NewRouter()
	g := r.Group("/api")
	g.Use(envelope.Middleware())

	type metaResult struct {
		OK      bool           `json:"ok"`
		Page    int            `json:"page"`
		Keyword string         `json:"keyword"`
		Map     map[string]any `json:"map"`
		MapNil  bool           `json:"mapNil"`
		MapLen  int            `json:"mapLen"`
		Action  string         `json:"action"`
	}
	g.POST("/meta", func(c *web.Context) {
		var m metaPayload
		ok := envelope.GetMeta(c, &m)
		mm := envelope.GetMetaMap(c)
		c.JSON(http.StatusOK, metaResult{
			OK: ok, Page: m.Page, Keyword: m.Keyword,
			Map: mm, MapNil: mm == nil, MapLen: len(mm),
			Action: envelope.GetAction(c),
		})
	})
	r.POST("/direct", func(c *web.Context) {
		c.Set("envelope.meta", "not-raw")
		c.Set("envelope.action", 123)
		var m metaPayload
		ok := envelope.GetMeta(c, &m)
		mm := envelope.GetMetaMap(c)
		c.JSON(http.StatusOK, metaResult{
			OK: ok, Map: mm, MapNil: mm == nil, MapLen: len(mm),
			Action: envelope.GetAction(c),
		})
	})
	r.POST("/empty-meta", func(c *web.Context) {
		c.Set("envelope.meta", json.RawMessage{})
		var m metaPayload
		ok := envelope.GetMeta(c, &m)
		mm := envelope.GetMetaMap(c)
		c.JSON(http.StatusOK, metaResult{
			OK: ok, Map: mm, MapNil: mm == nil, MapLen: len(mm),
		})
	})

	cases := []struct {
		name       string
		path       string
		body       string
		wantOK     bool
		wantPage   int
		wantKw     string
		wantAction string
		wantMapLen int
	}{
		{"valid meta", "/api/meta", `{"action":"do","data":{},"meta":{"page":3,"keyword":"k"}}`, true, 3, "k", "do", 2},
		{"meta missing", "/api/meta", `{"action":"do","data":{}}`, false, 0, "", "do", 0},
		{"invalid meta array", "/api/meta", `{"action":"do","data":{},"meta":[1,2]}`, false, 0, "", "do", 0},
		{"invalid meta type", "/api/meta", `{"action":"do","data":{},"meta":"str"}`, false, 0, "", "do", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := postJSON(t, r, tc.path, "application/json", tc.body)
			var got metaResult
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode: %v body=%s", err, rec.Body.String())
			}
			if got.OK != tc.wantOK || got.Page != tc.wantPage || got.Keyword != tc.wantKw {
				t.Fatalf("meta = %+v, want ok=%v page=%d kw=%q", got, tc.wantOK, tc.wantPage, tc.wantKw)
			}
			if got.Action != tc.wantAction {
				t.Fatalf("action = %q, want %q", got.Action, tc.wantAction)
			}
			if got.MapNil || got.MapLen != tc.wantMapLen {
				t.Fatalf("map = %#v nil=%v, want len %d", got.Map, got.MapNil, tc.wantMapLen)
			}
			if tc.name == "valid meta" && (got.Map["keyword"] != "k" || got.Map["page"] != float64(3)) {
				t.Fatalf("map 内容不正确: %#v", got.Map)
			}
		})
	}

	t.Run("wrong ctx meta and action types", func(t *testing.T) {
		rec := postJSON(t, r, "/direct", "application/json", `{}`)
		var got metaResult
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v body=%s", err, rec.Body.String())
		}
		if got.OK || got.MapNil || got.MapLen != 0 || got.Action != "" {
			t.Fatalf("wrong types got %+v", got)
		}
	})

	t.Run("empty raw meta", func(t *testing.T) {
		rec := postJSON(t, r, "/empty-meta", "application/json", `{}`)
		var got metaResult
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v body=%s", err, rec.Body.String())
		}
		if got.OK || got.MapNil || got.MapLen != 0 {
			t.Fatalf("empty raw meta got %+v", got)
		}
	})
}

func TestMetaToQuery(t *testing.T) {
	r := web.NewRouter()
	g := r.Group("/api")
	g.Use(envelope.Middleware())

	g.POST("/q", func(c *web.Context) {
		envelope.MetaToQuery(c)
		c.JSON(http.StatusOK, c.Request.URL.Query())
	})
	g.POST("/raw", func(c *web.Context) {
		envelope.MetaToQuery(c)
		c.JSON(http.StatusOK, map[string]string{"raw": c.Request.URL.RawQuery})
	})

	t.Run("converts all value kinds", func(t *testing.T) {
		body := `{"data":{},"meta":{"pageSize":50,"name":"alice","empty":"","flag":true,"nothing":null,"num":3,"tags":["a","b"],"obj":{"k":"v"}}}`
		req := httptest.NewRequest(http.MethodPost, "/api/q?keep=1&name=old", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		var q map[string][]string
		if err := json.Unmarshal(rec.Body.Bytes(), &q); err != nil {
			t.Fatalf("decode: %v body=%s", err, rec.Body.String())
		}
		want := map[string]string{
			"keep":      "1",
			"page_size": "50",
			"name":      "alice",
			"flag":      "true",
			"num":       "3",
			"tags":      "[a b]",
			"obj":       "map[k:v]",
		}
		for k, w := range want {
			if len(q[k]) != 1 || q[k][0] != w {
				t.Fatalf("query[%s] = %v, want [%s] (all=%v)", k, q[k], w, q)
			}
		}
		for _, k := range []string{"empty", "nothing"} {
			if _, ok := q[k]; ok {
				t.Fatalf("query 不应包含 %q: %v", k, q)
			}
		}
	})

	t.Run("empty meta keeps raw query", func(t *testing.T) {
		body := `{"data":{}}`
		req := httptest.NewRequest(http.MethodPost, "/api/raw?keep=1&x=2", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var got map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v body=%s", err, rec.Body.String())
		}
		if got["raw"] != "keep=1&x=2" {
			t.Fatalf("raw query = %q, want unchanged", got["raw"])
		}
	})

	t.Run("empty meta object keeps raw query", func(t *testing.T) {
		body := `{"data":{},"meta":{}}`
		req := httptest.NewRequest(http.MethodPost, "/api/raw?keep=1", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var got map[string]string
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		if got["raw"] != "keep=1" {
			t.Fatalf("raw query = %q, want unchanged", got["raw"])
		}
	})
}

func TestRequestIDAndTimestamp(t *testing.T) {
	r := web.NewRouter()
	g := r.Group("/api")
	g.Use(envelope.Middleware())

	type ridResult struct {
		First  string `json:"first"`
		Second string `json:"second"`
	}
	g.POST("/rid", func(c *web.Context) {
		first := envelope.RequestID(c)
		second := envelope.RequestID(c)
		c.JSON(http.StatusOK, ridResult{First: first, Second: second})
	})

	t.Run("reuses envelope request id", func(t *testing.T) {
		rec := postJSON(t, r, "/api/rid", "application/json", `{"requestId":"fixed-1","data":{}}`)
		var got ridResult
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if got.First != "fixed-1" || got.Second != "fixed-1" {
			t.Fatalf("got %+v, want fixed-1", got)
		}
	})

	t.Run("generates and caches uuid", func(t *testing.T) {
		rec := postJSON(t, r, "/api/rid", "application/json", `{"data":{}}`)
		var got ridResult
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if got.First == "" || got.First != got.Second {
			t.Fatalf("应生成并复用 requestId: %+v", got)
		}
		if len(got.First) != 36 || strings.Count(got.First, "-") != 4 {
			t.Fatalf("requestId 不像 UUID: %q", got.First)
		}
	})

	t.Run("replaces empty or wrong type", func(t *testing.T) {
		var first, d string
		r2 := web.NewRouter()
		r2.GET("/rid", func(c *web.Context) {
			c.Set("envelope.requestID", "")
			first = envelope.RequestID(c)
			c.Set("envelope.requestID", 123)
			d = envelope.RequestID(c)
			c.JSON(http.StatusOK, map[string]string{"ok": "1"})
		})
		rec := httptest.NewRecorder()
		r2.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/rid", nil))
		if first == "" || d == "" || d == first {
			t.Fatalf("first=%q d=%q，应重新生成", first, d)
		}
	})

	t.Run("timestamp is current millis", func(t *testing.T) {
		before := time.Now().UnixMilli()
		ts := envelope.Timestamp()
		after := time.Now().UnixMilli()
		if ts < before || ts > after {
			t.Fatalf("timestamp %d not in [%d, %d]", ts, before, after)
		}
	})
}

func TestGetMetaNilDestReturnsFalse(t *testing.T) {
	r := web.NewRouter()
	r.Use(envelope.Middleware())
	var got bool
	r.POST("/meta", func(c *web.Context) {
		got = envelope.GetMeta(c, nil)
		c.JSON(http.StatusOK, map[string]any{})
	})
	rec := postJSON(t, r, "/meta", "application/json", `{"data":{},"meta":{"a":1}}`)
	if rec.Code != http.StatusOK || got {
		t.Fatalf("nil dest 应返回 false，got=%v code=%d", got, rec.Code)
	}
}
