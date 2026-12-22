package cronjob

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
)

type cjResp struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func cjCall(t *testing.T, h http.Handler, path string, data any) cjResp {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"action": "call", "data": data, "meta": map[string]any{"page": 1, "pageSize": 10}})
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out cjResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return out
}

func TestCronjobHTTPContract(t *testing.T) {
	testutil.NewTestDB(t, &CronJob{}, &CronJobRun{})
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)

	// preview 合法表达式
	ok := cjCall(t, r, "/api/v1/cron-jobs/preview", map[string]any{"cronExpr": "0 0 * * * *", "count": 3})
	if ok.Code != 0 {
		t.Fatalf("preview 合法表达式失败: %+v", ok)
	}
	var prev struct {
		Valid    bool     `json:"valid"`
		NextRuns []string `json:"nextRuns"`
	}
	if err := json.Unmarshal(ok.Data, &prev); err != nil || !prev.Valid || len(prev.NextRuns) != 3 {
		t.Fatalf("preview 结果不正确: %+v err=%v", prev, err)
	}

	// preview 非法表达式
	bad := cjCall(t, r, "/api/v1/cron-jobs/preview", map[string]any{"cronExpr": "not a cron"})
	if bad.Code == 0 {
		t.Fatalf("非法 cron 表达式应失败: %+v", bad)
	}

	// 空表达式
	empty := cjCall(t, r, "/api/v1/cron-jobs/preview", map[string]any{"cronExpr": ""})
	if empty.Code != 40001 || empty.Message != "cron 表达式不能为空" {
		t.Fatalf("空表达式应返回 40001: %+v", empty)
	}

	// 列表空数据
	list := cjCall(t, r, "/api/v1/cron-jobs/list", map[string]any{})
	if list.Code != 0 {
		t.Fatalf("list 失败: %+v", list)
	}

	// 手动运行不存在的任务
	run := cjCall(t, r, "/api/v1/cron-jobs/run", map[string]any{"id": 999999})
	if run.Code != 40400 {
		t.Fatalf("不存在任务应返回 40404/40400: %+v", run)
	}
}
