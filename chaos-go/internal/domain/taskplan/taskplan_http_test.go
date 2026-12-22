package taskplan

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
)

type tpEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func newTaskplanRouter() http.Handler {
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)
	return r
}

func tpCall(t *testing.T, h http.Handler, path string, data any) tpEnvelope {
	t.Helper()
	if data == nil {
		data = map[string]any{}
	}
	body, err := json.Marshal(map[string]any{
		"action": "call",
		"data":   data,
	})
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	var out tpEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode envelope (%s): %v", rec.Body.String(), err)
	}
	return out
}

func tpCallOK(t *testing.T, h http.Handler, path string, data any, dst any) {
	t.Helper()
	out := tpCall(t, h, path, data)
	if out.Code != 0 {
		t.Fatalf("%s 期望 code=0，得到 %+v", path, out)
	}
	if dst != nil {
		if err := json.Unmarshal(out.Data, dst); err != nil {
			t.Fatalf("%s 解析 data 失败: %v, data=%s", path, err, out.Data)
		}
	}
}

func TestPlanTodoLifecycleHTTP(t *testing.T) {
	db := testutil.NewTestDB(t, &TaskPlan{}, &Task{})
	h := newTaskplanRouter()

	startedAt := time.Now().Add(-time.Hour).Format(time.RFC3339)
	var created PlanResponse
	tpCallOK(t, h, "/api/v1/task-plans/create", map[string]any{
		"name":      "数学复习",
		"planType":  "todo",
		"startedAt": startedAt,
	}, &created)
	if created.ID == 0 || created.Name != "数学复习" || created.Status != TaskPlanStatusCreated {
		t.Fatalf("创建计划返回不正确: %+v", created)
	}
	if created.FirstTask == nil && len(created.FirstTask) == 0 {
		t.Fatalf("todo 计划应生成首个任务: %+v", created)
	}
	var taskCount int64
	db.Model(&Task{}).Where("plan_id = ?", created.ID).Count(&taskCount)
	if taskCount != 1 {
		t.Fatalf("todo 计划应生成 1 个任务，实际 %d", taskCount)
	}

	// 缺少 startedAt 的 todo 应被拒绝
	bad := tpCall(t, h, "/api/v1/task-plans/create", map[string]any{"name": "缺时间", "planType": "todo"})
	if bad.Code != 40001 {
		t.Fatalf("缺 startedAt 应返回 40001，得到 %+v", bad)
	}

	var got TaskPlan
	tpCallOK(t, h, "/api/v1/task-plans/get", map[string]any{"id": created.ID}, &got)
	if got.ID != created.ID || got.Name != "数学复习" {
		t.Fatalf("get 返回不正确: %+v", got)
	}

	var list []TaskPlan
	tpCallOK(t, h, "/api/v1/task-plans/list?planType=todo", map[string]any{}, &list)
	if len(list) != 1 || list[0].ID != created.ID {
		t.Fatalf("list 返回不正确: %+v", list)
	}

	var tree []TaskPlanTree
	tpCallOK(t, h, "/api/v1/task-plans/tree", map[string]any{}, &tree)
	if len(tree) != 1 || tree[0].ID != created.ID {
		t.Fatalf("tree 返回不正确: %+v", tree)
	}

	var updated TaskPlan
	tpCallOK(t, h, "/api/v1/task-plans/update", map[string]any{
		"id":       created.ID,
		"name":     "数学复习-改",
		"planType": "todo",
	}, &updated)
	if updated.Name != "数学复习-改" {
		t.Fatalf("update 未生效: %+v", updated)
	}

	var state PlanStateResponse
	tpCallOK(t, h, "/api/v1/task-plans/start", map[string]any{"id": created.ID}, &state)
	if state.Status != TaskPlanStatusStarted {
		t.Fatalf("start 后状态应为 started，得到 %+v", state)
	}

	var pending struct {
		List       []PendingTask `json:"list"`
		Pagination struct {
			Total int64 `json:"total"`
		} `json:"pagination"`
	}
	tpCallOK(t, h, "/api/v1/task-plans/tasks/pending?planId="+itoa(created.ID), map[string]any{}, &pending)
	if pending.Pagination.Total != 1 || len(pending.List) != 1 {
		t.Fatalf("pending 应返回 1 条任务，得到 %+v", pending)
	}
	taskID := pending.List[0].ID

	var completed TaskView
	tpCallOK(t, h, "/api/v1/task-plans/tasks/complete", map[string]any{"id": taskID}, &completed)
	if completed["status"] != string(TaskStatusDone) {
		t.Fatalf("完成任务后状态应为 done，得到 %+v", completed)
	}

	var completedPlan TaskPlan
	tpCallOK(t, h, "/api/v1/task-plans/complete", map[string]any{"id": created.ID}, &completedPlan)
	if completedPlan.Status != TaskPlanStatusCompleted {
		t.Fatalf("complete 后计划状态应为 completed，得到 %+v", completedPlan)
	}

	var archived TaskPlan
	tpCallOK(t, h, "/api/v1/task-plans/archive", map[string]any{"id": created.ID}, &archived)
	if archived.Status != TaskPlanStatusArchived {
		t.Fatalf("archive 后计划状态应为 archived，得到 %+v", archived)
	}

	var deleted DeletePlanResponse
	tpCallOK(t, h, "/api/v1/task-plans/delete", map[string]any{"id": created.ID}, &deleted)
	if deleted.Message != "删除成功" || deleted.Cascade {
		t.Fatalf("删除返回不正确: %+v", deleted)
	}

	missing := tpCall(t, h, "/api/v1/task-plans/get", map[string]any{"id": created.ID})
	if missing.Code != 40400 {
		t.Fatalf("删除后查询应返回 40400，得到 %+v", missing)
	}
}

func TestPlanIntervalTasksHTTP(t *testing.T) {
	testutil.NewTestDB(t, &TaskPlan{}, &Task{})
	h := newTaskplanRouter()

	var created PlanResponse
	tpCallOK(t, h, "/api/v1/task-plans/create", map[string]any{
		"name":     "间隔复习",
		"planType": "interval",
	}, &created)

	var state PlanStateResponse
	tpCallOK(t, h, "/api/v1/task-plans/start", map[string]any{"id": created.ID}, &state)
	if state.Status != TaskPlanStatusStarted || len(state.FirstTask) == 0 {
		t.Fatalf("interval start 应生成首个任务，得到 %+v", state)
	}

	var pending struct {
		List []PendingTask `json:"list"`
	}
	tpCallOK(t, h, "/api/v1/task-plans/tasks/pending?planId="+itoa(created.ID), map[string]any{}, &pending)
	if len(pending.List) != 1 {
		t.Fatalf("pending 应返回 1 条任务，得到 %+v", pending.List)
	}
	taskID := pending.List[0].ID

	// interval 完成必须带 rating
	noRating := tpCall(t, h, "/api/v1/task-plans/tasks/complete", map[string]any{"id": taskID})
	if noRating.Code != 40001 {
		t.Fatalf("interval 完成不带 rating 应返回 40001，得到 %+v", noRating)
	}

	// 延期
	tpCallOK(t, h, "/api/v1/task-plans/tasks/postpone", map[string]any{"id": taskID, "days": 1}, nil)
	badPostpone := tpCall(t, h, "/api/v1/task-plans/tasks/postpone", map[string]any{"id": taskID, "days": 0})
	if badPostpone.Code != 40001 || badPostpone.Message != "延期天数必须为正整数" {
		t.Fatalf("非法延期参数应返回 40001，得到 %+v", badPostpone)
	}

	// 批量延期：有效 + 不存在
	var batch BatchPostponeResult
	tpCallOK(t, h, "/api/v1/task-plans/tasks/batchPostpone", map[string]any{
		"ids":  []int{taskID, 999999},
		"days": 1,
	}, &batch)
	if batch.Postponed != 1 || batch.Skipped != 1 {
		t.Fatalf("批量延期结果不正确: %+v", batch)
	}

	// 计划级复习评分（FSRS）
	var review ReviewResponse
	tpCallOK(t, h, "/api/v1/task-plans/review", map[string]any{
		"id":     created.ID,
		"rating": 3,
		"answer": "回忆内容",
	}, &review)
	if review.PlanID != created.ID || review.FsrsReps < 1 || review.NextReviewAt == nil {
		t.Fatalf("复习结果不正确: %+v", review)
	}
	invalidReview := tpCall(t, h, "/api/v1/task-plans/review", map[string]any{"id": created.ID, "rating": 9})
	if invalidReview.Code != 40001 {
		t.Fatalf("非法评分应返回 40001，得到 %+v", invalidReview)
	}

	// 取消当前活动任务（复习后生成了下一条任务）
	var pending2 struct {
		List []PendingTask `json:"list"`
	}
	tpCallOK(t, h, "/api/v1/task-plans/tasks/pending?planId="+itoa(created.ID)+"&early=1", map[string]any{}, &pending2)
	if len(pending2.List) == 0 {
		t.Fatalf("复习后应存在下一条待办任务")
	}
	var cancelled TaskView
	tpCallOK(t, h, "/api/v1/task-plans/tasks/cancel", map[string]any{"id": pending2.List[0].ID}, &cancelled)
	if cancelled["status"] != string(TaskStatusCancelled) {
		t.Fatalf("取消后状态应为 cancelled，得到 %+v", cancelled)
	}

	// 挂起 / 恢复 / 优先级
	tpCallOK(t, h, "/api/v1/task-plans/suspend", map[string]any{"id": created.ID}, nil)
	var suspended TaskPlan
	tpCallOK(t, h, "/api/v1/task-plans/get", map[string]any{"id": created.ID}, &suspended)
	if !suspended.IsSuspended {
		t.Fatalf("挂起后 IsSuspended 应为 true")
	}
	tpCallOK(t, h, "/api/v1/task-plans/resume", map[string]any{"id": created.ID}, nil)
	tpCallOK(t, h, "/api/v1/task-plans/setPriority", map[string]any{"id": created.ID, "priority": 3}, nil)
	var prioritized TaskPlan
	tpCallOK(t, h, "/api/v1/task-plans/get", map[string]any{"id": created.ID}, &prioritized)
	if prioritized.Priority != 3 {
		t.Fatalf("优先级应为 3，得到 %d", prioritized.Priority)
	}

	// 有活动任务时非级联删除应被拒绝
	denyDelete := tpCall(t, h, "/api/v1/task-plans/delete", map[string]any{"id": created.ID})
	if denyDelete.Code != 40001 {
		t.Fatalf("存在未完成任务时删除应返回 40001，得到 %+v", denyDelete)
	}
	var cascadeDelete DeletePlanResponse
	tpCallOK(t, h, "/api/v1/task-plans/delete?cascade=true", map[string]any{"id": created.ID}, &cascadeDelete)
	if cascadeDelete.DeletedPlanCount == nil || *cascadeDelete.DeletedPlanCount != 1 {
		t.Fatalf("级联删除计数不正确: %+v", cascadeDelete)
	}
}

func TestTaskStatsHTTP(t *testing.T) {
	testutil.NewTestDB(t, &TaskPlan{}, &Task{})
	h := newTaskplanRouter()

	// 造一条已完成的待办任务
	var created PlanResponse
	tpCallOK(t, h, "/api/v1/task-plans/create", map[string]any{
		"name":      "统计根计划",
		"planType":  "todo",
		"startedAt": time.Now().Add(-time.Hour).Format(time.RFC3339),
	}, &created)
	tpCallOK(t, h, "/api/v1/task-plans/start", map[string]any{"id": created.ID}, nil)
	var pending struct {
		List []PendingTask `json:"list"`
	}
	tpCallOK(t, h, "/api/v1/task-plans/tasks/pending?planId="+itoa(created.ID), map[string]any{}, &pending)
	tpCallOK(t, h, "/api/v1/task-plans/tasks/complete", map[string]any{"id": pending.List[0].ID}, nil)

	var daily []DailyPoint
	tpCallOK(t, h, "/api/v1/task-plans/tasks/dailyStats?days=7", map[string]any{}, &daily)
	if len(daily) != 8 {
		t.Fatalf("dailyStats(days=7) 应返回 8 个点，得到 %d", len(daily))
	}
	todayKey := time.Now().Format("2006-01-02")
	foundToday := false
	for _, p := range daily {
		if p.Date == todayKey {
			foundToday = true
			if p.Count < 1 {
				t.Fatalf("今日完成计数应 >=1，得到 %+v", p)
			}
		}
	}
	if !foundToday {
		t.Fatalf("dailyStats 缺少今日数据: %+v", daily)
	}

	today := time.Now().Format("2006-01-02")
	var active []DailyPoint
	tpCallOK(t, h, "/api/v1/task-plans/tasks/activeStats?start="+today+"&end="+today, map[string]any{}, &active)
	if len(active) == 0 || active[0].Date != today {
		t.Fatalf("activeStats 返回不正确: %+v", active)
	}

	var contrib ContributionStats
	tpCallOK(t, h, "/api/v1/task-plans/tasks/contributionStats?planId="+itoa(created.ID), map[string]any{}, &contrib)
	if contrib.RootName != "统计根计划" || len(contrib.Items) != 1 || contrib.Items[0].ID != created.ID {
		t.Fatalf("contributionStats 返回不正确: %+v", contrib)
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
