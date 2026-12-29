package taskflow

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
)

type tfEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func newTaskflowRouter() http.Handler {
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)
	return r
}

func tfCall(t *testing.T, h http.Handler, path string, data any) tfEnvelope {
	t.Helper()
	if data == nil {
		data = map[string]any{}
	}
	body, err := json.Marshal(map[string]any{"action": "call", "data": data})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out tfEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode envelope (%s): %v", path, err)
	}
	return out
}

func tfCallOK(t *testing.T, h http.Handler, path string, data any, dst any) {
	t.Helper()
	out := tfCall(t, h, path, data)
	if out.Code != 0 {
		t.Fatalf("%s 期望 code=0，得到 %+v", path, out)
	}
	if dst != nil {
		if err := json.Unmarshal(out.Data, dst); err != nil {
			t.Fatalf("%s 解析 data 失败: %v, data=%s", path, err, out.Data)
		}
	}
}

func TestTaskflowHTTPLifecycle(t *testing.T) {
	testutil.NewTestDB(t, tfModels()...)
	h := newTaskflowRouter()

	// 类型元数据
	var types []TaskType
	tfCallOK(t, h, "/api/v1/taskflow/types/list", nil, &types)
	if len(types) < 6 {
		t.Fatalf("类型元数据不足: %d", len(types))
	}

	// 项目
	var proj ProjectView
	tfCallOK(t, h, "/api/v1/taskflow/projects/create", map[string]any{"name": "学习计划"}, &proj)
	var tree []ProjectView
	tfCallOK(t, h, "/api/v1/taskflow/projects/tree", nil, &tree)
	if len(tree) != 1 || tree[0].ID != proj.ID {
		t.Fatalf("项目树错误: %+v", tree)
	}

	// 任务（card）
	var created CreateTaskResult
	tfCallOK(t, h, "/api/v1/taskflow/tasks/create", map[string]any{
		"title": "HTTP 缓存", "kind": "card", "projectId": proj.ID, "startNow": true,
	}, &created)
	if created.FirstOccurrence == nil {
		t.Fatal("card 应有首实例")
	}

	// 待办视图
	var pending struct {
		List       []OccurrenceView `json:"list"`
		Pagination struct {
			Total int64 `json:"total"`
		} `json:"pagination"`
	}
	tfCallOK(t, h, "/api/v1/taskflow/occurrences/pending", map[string]any{}, &pending)
	if pending.Pagination.Total != 1 || pending.List[0].TaskTitle != "HTTP 缓存" {
		t.Fatalf("待办视图错误: %+v", pending)
	}
	if pending.List[0].ProjectName != "学习计划" {
		t.Fatalf("项目名联表错误: %s", pending.List[0].ProjectName)
	}

	// 完成（带评分）
	var done CompleteResult
	tfCallOK(t, h, "/api/v1/taskflow/occurrences/complete", map[string]any{
		"id": created.FirstOccurrence.ID, "outcome": map[string]any{"rating": 3, "answer": "强缓存/协商缓存"},
	}, &done)
	if done.NextOccurrence == nil {
		t.Fatal("card 完成后应有下一实例")
	}

	// 历史与事件
	var history []OccurrenceView
	tfCallOK(t, h, "/api/v1/taskflow/occurrences/list", map[string]any{"id": created.Task.ID}, &history)
	if len(history) != 2 {
		t.Fatalf("历史应有 2 条实例: %d", len(history))
	}
	var events []EventView
	tfCallOK(t, h, "/api/v1/taskflow/tasks/events", map[string]any{"id": created.Task.ID}, &events)
	if len(events) < 2 {
		t.Fatalf("事件不足: %d", len(events))
	}

	// 统计
	var daily []DailyPoint
	tfCallOK(t, h, "/api/v1/taskflow/stats/daily?days=7", nil, &daily)
	if len(daily) != 7 {
		t.Fatalf("daily 应 7 天: %d", len(daily))
	}
	if daily[6].Count != 1 {
		t.Fatalf("今天完成数应为 1: %+v", daily[6])
	}
	var contrib ContributionStats
	tfCallOK(t, h, "/api/v1/taskflow/stats/contribution?projectId="+strconv.Itoa(proj.ID), nil, &contrib)
	if len(contrib.Items) != 1 || contrib.Items[0].Total != 1 {
		t.Fatalf("贡献统计错误: %+v", contrib)
	}

	// 详情含统计与卡
	var detail TaskView
	tfCallOK(t, h, "/api/v1/taskflow/tasks/get", map[string]any{"id": created.Task.ID}, &detail)
	if detail.Card == nil || detail.Card.Reps != 1 || detail.Stats == nil || detail.Stats.Completed != 1 {
		t.Fatalf("详情错误: %+v", detail)
	}

	// 错误码
	if out := tfCall(t, h, "/api/v1/taskflow/tasks/get", map[string]any{"id": 999999}); out.Code != 40400 {
		t.Fatalf("缺失任务应 40400: %d", out.Code)
	}
	if out := tfCall(t, h, "/api/v1/taskflow/occurrences/complete", map[string]any{"id": created.FirstOccurrence.ID}); out.Code != 40001 {
		t.Fatalf("重复完成应 40001: %d", out.Code)
	}
	if out := tfCall(t, h, "/api/v1/taskflow/tasks/create", map[string]any{"title": "x", "kind": "bogus"}); out.Code != 40001 {
		t.Fatalf("未知类型应 40001: %d", out.Code)
	}
	if out := tfCall(t, h, "/api/v1/taskflow/occurrences/postpone", map[string]any{"id": created.FirstOccurrence.ID, "days": 0}); out.Code != 40001 {
		t.Fatalf("非法延期应 40001: %d", out.Code)
	}
}

func TestTaskflowHTTPWorkTransition(t *testing.T) {
	testutil.NewTestDB(t, tfModels()...)
	h := newTaskflowRouter()

	var created CreateTaskResult
	tfCallOK(t, h, "/api/v1/taskflow/tasks/create", map[string]any{"title": "需求A", "kind": "work", "startNow": true}, &created)

	if out := tfCall(t, h, "/api/v1/taskflow/tasks/transition", map[string]any{"id": created.Task.ID, "to": "done"}); out.Code != 40001 {
		t.Fatalf("跳级流转应 40001: %d", out.Code)
	}
	var v TaskView
	tfCallOK(t, h, "/api/v1/taskflow/tasks/transition", map[string]any{"id": created.Task.ID, "to": "developing"}, &v)
	if v.WorkflowState != "developing" {
		t.Fatalf("流转失败: %s", v.WorkflowState)
	}
	tfCallOK(t, h, "/api/v1/taskflow/tasks/pause", map[string]any{"id": created.Task.ID}, &v)
	if v.Status != "paused" {
		t.Fatal("暂停失败")
	}
	tfCallOK(t, h, "/api/v1/taskflow/tasks/resume", map[string]any{"id": created.Task.ID}, &v)
	if v.Status != "active" {
		t.Fatal("恢复失败")
	}
	tfCallOK(t, h, "/api/v1/taskflow/tasks/complete", map[string]any{"id": created.Task.ID}, &v)
	if v.Status != "completed" || v.WorkflowState != "done" {
		t.Fatalf("完成投影错误: %+v", v)
	}
	tfCallOK(t, h, "/api/v1/taskflow/tasks/archive", map[string]any{"id": created.Task.ID, "archived": true}, &v)
	if !v.Archived {
		t.Fatal("归档失败")
	}
}