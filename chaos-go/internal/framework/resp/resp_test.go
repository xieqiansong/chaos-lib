package resp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"chaos-go/internal/framework/web"
)

type body struct {
	Code      int             `json:"code"`
	Message   string          `json:"message"`
	Data      json.RawMessage `json:"data"`
	RequestID string          `json:"requestId"`
	Timestamp int64           `json:"timestamp"`
}

func TestRespHelpers(t *testing.T) {
	r := web.NewRouter()
	r.GET("/ok", func(c *web.Context) { Success(c, map[string]string{"k": "v"}) })
	r.GET("/okmsg", func(c *web.Context) { SuccessMsg(c, "自定义", nil) })
	r.GET("/err400", func(c *web.Context) { Error(c, http.StatusBadRequest, "bad") })
	r.GET("/err404", func(c *web.Context) { Error(c, http.StatusNotFound, "nf") })
	r.GET("/err500", func(c *web.Context) { Error(c, http.StatusInternalServerError, "fail") })
	r.GET("/err200", func(c *web.Context) { Error(c, http.StatusOK, "downgrade") })
	r.GET("/code", func(c *web.Context) { ErrorCode(c, 40100, "unauth") })
	r.GET("/codeneg", func(c *web.Context) { ErrorCode(c, -5, "neg") })

	cases := []struct {
		path     string
		wantCode int
		wantMsg  string
	}{
		{"/ok", CodeOK, "ok"},
		{"/okmsg", CodeOK, "自定义"},
		{"/err400", CodeInvalidParam, "bad"},
		{"/err404", CodeNotFound, "nf"},
		{"/err500", CodeSystemError, "fail"},
		{"/err200", CodeInvalidParam, "downgrade"},
		{"/code", CodeUnauthorized, "unauth"},
		{"/codeneg", CodeSystemError, "neg"},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s HTTP 状态应为 200，得到 %d", tc.path, rec.Code)
		}
		var got body
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("%s decode: %v", tc.path, err)
		}
		if got.Code != tc.wantCode || got.Message != tc.wantMsg {
			t.Fatalf("%s 响应不正确: %+v", tc.path, got)
		}
		if got.RequestID == "" || got.Timestamp == 0 {
			t.Fatalf("%s 缺少 requestId/timestamp: %+v", tc.path, got)
		}
	}

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ok", nil))
	var got body
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if string(got.Data) != `{"k":"v"}` {
		t.Fatalf("Success data 不正确: %s", got.Data)
	}

	// 状态码映射
	if statusToCode(422) != CodeInvalidParam || statusToCode(403) != CodeForbidden || statusToCode(409) != CodeConflict || statusToCode(502) != CodeSystemError || statusToCode(418) != CodeInvalidParam {
		t.Fatalf("statusToCode 映射不正确")
	}
}
