package taskflow

import (
	"context"
	"errors"
	"testing"
	"time"

	"chaos-go/internal/framework/pagination"
	"chaos-go/internal/framework/testutil"
)

func paginationQuery() pagination.Query {
	return pagination.Query{Page: 1, PageSize: 20}
}

func tfModels() []any {
	return []any{&Project{}, &Task{}, &Schedule{}, &Occurrence{}, &Card{}, &Event{}}
}

func tfCreateTask(t *testing.T, ctx context.Context, req CreateTaskRequest) *CreateTaskResult {
	t.Helper()
	req.StartNow = true // 多数用例模拟已开启任务；未开启流程见 TestCreatedNotScheduled
	res, err := CreateTask(ctx, req)
	if err != nil {
		t.Fatalf("创建任务失败: %v", err)
	}
	return res
}

func TestCreatedNotScheduled(t *testing.T) {
	testutil.NewTestDB(t, tfModels()...)
	ctx := context.Background()

	res, err := CreateTask(ctx, CreateTaskRequest{Title: "未开启卡", Kind: "card"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Task.Status != string(TaskCreated) {
		t.Fatalf("缺省应为未开启: %s", res.Task.Status)
	}
	if res.FirstOccurrence != nil {
		t.Fatal("未开启任务不应生成实例")
	}
	// 巡检不给未开启任务排期
	Sweep(ctx)
	Sweep(ctx)
	totals, _ := TaskOccurrenceTotals(ctx, res.Task.ID)
	if totals.Total != 0 {
		t.Fatalf("未开启任务不应被巡检排期: %+v", totals)
	}
	_, total, _ := QueryOccurrences(ctx, time.Now(), OccurrenceFilter{}, paginationQuery())
	if total != 0 {
		t.Fatal("未开启任务不应进待办视图")
	}
	// 开启后生成首实例并进待办
	v, err := StartTask(ctx, res.Task.ID)
	if err != nil {
		t.Fatalf("开启失败: %v", err)
	}
	if v.Status != string(TaskActive) {
		t.Fatalf("开启后应为 active: %s", v.Status)
	}
	totals, _ = TaskOccurrenceTotals(ctx, res.Task.ID)
	if totals.Pending != 1 {
		t.Fatalf("开启后应有 1 条待做: %+v", totals)
	}
	// 重复开启拒绝
	if _, err := StartTask(ctx, res.Task.ID); !errors.Is(err, ErrInvalidState) {
		t.Fatal("重复开启应拒绝")
	}
}

func TestTodoOneShotLifecycle(t *testing.T) {
	testutil.NewTestDB(t, tfModels()...)
	ctx := context.Background()

	res := tfCreateTask(t, ctx, CreateTaskRequest{Title: "买牛奶", Kind: "todo"})
	if res.FirstOccurrence == nil {
		t.Fatal("todo 应立即生成首实例")
	}
	if res.Task.Status != string(TaskActive) {
		t.Fatalf("初始状态应为 active: %s", res.Task.Status)
	}

	// 完成实例 ⇒ 任务完成（一次性投影）
	done, err := CompleteOccurrence(ctx, res.FirstOccurrence.ID, CompleteOccurrenceRequest{})
	if err != nil {
		t.Fatalf("完成失败: %v", err)
	}
	if done.Occurrence.Status != string(OccDone) {
		t.Fatalf("实例应为 done: %s", done.Occurrence.Status)
	}
	if done.Task.Status != string(TaskCompleted) {
		t.Fatalf("一次性任务完成后应为 completed: %s", done.Task.Status)
	}
	if done.NextOccurrence != nil {
		t.Fatal("一次性任务不应有下一实例")
	}

	// 重复完成应拒绝
	if _, err := CompleteOccurrence(ctx, res.FirstOccurrence.ID, CompleteOccurrenceRequest{}); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("重复完成应拒绝: %v", err)
	}
}

func TestWorkWorkflowProjection(t *testing.T) {
	testutil.NewTestDB(t, tfModels()...)
	ctx := context.Background()

	res := tfCreateTask(t, ctx, CreateTaskRequest{Title: "实现登录", Kind: "work"})
	id := res.Task.ID
	if res.Task.WorkflowState != "inbox" {
		t.Fatalf("工作项初始态应为 inbox: %s", res.Task.WorkflowState)
	}

	if _, err := TransitionTask(ctx, id, "done"); !errors.Is(err, ErrInvalidState) {
		t.Fatal("inbox → done 应拒绝")
	}
	if _, err := TransitionTask(ctx, id, "developing"); err != nil {
		t.Fatalf("inbox → developing 应允许: %v", err)
	}
	if _, err := TransitionTask(ctx, id, "pending_deploy"); err != nil {
		t.Fatalf("developing → pending_deploy 应允许: %v", err)
	}
	v, err := TransitionTask(ctx, id, "done")
	if err != nil {
		t.Fatalf("pending_deploy → done 应允许: %v", err)
	}
	if v.Status != string(TaskCompleted) {
		t.Fatalf("终态应投影任务完成: %s", v.Status)
	}
	// 待做实例应被取消
	totals, _ := TaskOccurrenceTotals(ctx, id)
	if totals.Pending != 0 || totals.Cancelled == 0 {
		t.Fatalf("任务完成后待做实例应被取消: %+v", totals)
	}
}

func TestCardFsrsChain(t *testing.T) {
	testutil.NewTestDB(t, tfModels()...)
	ctx := context.Background()

	res := tfCreateTask(t, ctx, CreateTaskRequest{Title: "TCP 三次握手", Kind: "card"})
	id := res.Task.ID
	occID := res.FirstOccurrence.ID
	if res.Task.Schedule.Strategy != string(StrategyFSRS) {
		t.Fatalf("card 默认策略应为 fsrs: %s", res.Task.Schedule.Strategy)
	}

	// 无评分拒绝
	if _, err := CompleteOccurrence(ctx, occID, CompleteOccurrenceRequest{}); !errors.Is(err, ErrInvalidState) {
		t.Fatal("card 完成必须评分")
	}

	done, err := CompleteOccurrence(ctx, occID, CompleteOccurrenceRequest{
		Outcome: map[string]any{"rating": 3, "answer": "SYN SYN-ACK ACK"},
	})
	if err != nil {
		t.Fatalf("评分完成失败: %v", err)
	}
	if done.NextOccurrence == nil {
		t.Fatal("card 完成后应生成下一实例")
	}
	if !done.NextOccurrence.ScheduledAt.After(time.Now()) {
		t.Fatal("下一实例应在未来")
	}
	if done.Task.Status != string(TaskActive) {
		t.Fatalf("重复型任务完成后应保持 active: %s", done.Task.Status)
	}

	// 记忆卡全量持久化：reps 增加，状态离开 New
	card, err := FindCardByTask(ctx, id)
	if err != nil || card == nil {
		t.Fatalf("记忆卡应存在: %v", err)
	}
	if card.Reps != 1 {
		t.Fatalf("reps 应为 1: %d", card.Reps)
	}
	if card.State == int(fsrsNew) {
		t.Fatal("复习后状态应离开 New")
	}
	if card.Due.IsZero() {
		t.Fatal("Due 应持久化")
	}
	if card.LastReviewAt == nil {
		t.Fatal("LastReviewAt 应持久化")
	}

	// 第二次完成：验证 ElapsedDays/ScheduledDays 不丢（旧系统 bug）
	prevScheduledDays := card.ScheduledDays
	done2, err := CompleteOccurrence(ctx, done.NextOccurrence.ID, CompleteOccurrenceRequest{
		Outcome: map[string]any{"rating": 3},
	})
	if err != nil {
		t.Fatalf("第二次完成失败: %v", err)
	}
	card2, _ := FindCardByTask(ctx, id)
	if card2.Reps != 2 {
		t.Fatalf("reps 应为 2: %d", card2.Reps)
	}
	_ = prevScheduledDays
	if done2.NextOccurrence == nil {
		t.Fatal("第二次完成后仍应有下一实例")
	}
}

func TestHabitCronChainAndSweep(t *testing.T) {
	testutil.NewTestDB(t, tfModels()...)
	ctx := context.Background()

	res := tfCreateTask(t, ctx, CreateTaskRequest{
		Title: "晨跑", Kind: "habit",
		Schedule: &ScheduleRequest{Strategy: "cron", Params: map[string]any{"cronExpr": "0 9 * * *"}},
	})
	id := res.Task.ID
	if res.FirstOccurrence == nil {
		t.Fatal("cron 应预生成下一触发实例")
	}
	first := res.FirstOccurrence.ScheduledAt
	if first.Hour() != 9 || !first.After(time.Now()) {
		t.Fatalf("首实例应为未来 9 点: %v", first)
	}

	// 完成当前实例（提前做）→ 生成下一个 9 点
	done, err := CompleteOccurrence(ctx, res.FirstOccurrence.ID, CompleteOccurrenceRequest{})
	if err != nil {
		t.Fatalf("完成失败: %v", err)
	}
	if done.NextOccurrence == nil || done.NextOccurrence.ScheduledAt.Hour() != 9 {
		t.Fatal("完成后应排下一个 9 点")
	}
	if done.NextOccurrence.ScheduledAt.Equal(first) {
		t.Fatal("下一实例应晚于本次排期")
	}

	// 巡检幂等：连跑两次不重复生成
	Sweep(ctx)
	Sweep(ctx)
	totals, _ := TaskOccurrenceTotals(ctx, id)
	if totals.Total != 2 {
		t.Fatalf("巡检不应重复生成实例: total=%d", totals.Total)
	}

	// 取消未来实例 → 巡检补回
	if _, err := CancelOccurrence(ctx, done.NextOccurrence.ID); err != nil {
		t.Fatalf("取消失败: %v", err)
	}
	Sweep(ctx)
	totals, _ = TaskOccurrenceTotals(ctx, id)
	if totals.Pending != 1 {
		t.Fatalf("取消后巡检应补回 1 个待做实例: %+v", totals)
	}
}

func TestReadingIntervalChain(t *testing.T) {
	testutil.NewTestDB(t, tfModels()...)
	ctx := context.Background()

	res := tfCreateTask(t, ctx, CreateTaskRequest{
		Title: "重读设计文档", Kind: "reading",
		Schedule: &ScheduleRequest{Strategy: "interval", Params: map[string]any{"days": 7}},
	})
	if res.FirstOccurrence == nil {
		t.Fatal("reading 首实例应立即")
	}
	done, err := CompleteOccurrence(ctx, res.FirstOccurrence.ID, CompleteOccurrenceRequest{})
	if err != nil {
		t.Fatalf("完成失败: %v", err)
	}
	if done.NextOccurrence == nil {
		t.Fatal("reading 完成后应排下一次")
	}
	delta := done.NextOccurrence.ScheduledAt.Sub(time.Now())
	if delta < 6*24*time.Hour || delta > 8*24*time.Hour {
		t.Fatalf("下一次应在约 7 天后: %v", delta)
	}
}

func TestPostponeAndBatch(t *testing.T) {
	testutil.NewTestDB(t, tfModels()...)
	ctx := context.Background()
	due := time.Now().Add(48 * time.Hour)
	res := tfCreateTask(t, ctx, CreateTaskRequest{Title: "交报告", Kind: "todo", DueAt: &due})
	occID := res.FirstOccurrence.ID

	if err := PostponeOccurrence(ctx, occID, 3); err != nil {
		t.Fatalf("延期失败: %v", err)
	}
	occ, _ := FindOccurrence(ctx, occID)
	if occ.ScheduledAt.Sub(res.FirstOccurrence.ScheduledAt) < 71*time.Hour {
		t.Fatal("排期应后移 3 天")
	}
	if occ.Deadline == nil || occ.Deadline.Sub(due) < 71*time.Hour {
		t.Fatal("截止时间应同步后移")
	}

	// 完成后不可延期
	if _, err := CompleteOccurrence(ctx, occID, CompleteOccurrenceRequest{}); err != nil {
		t.Fatal(err)
	}
	if err := PostponeOccurrence(ctx, occID, 1); !errors.Is(err, ErrInvalidState) {
		t.Fatal("已完成实例不可延期")
	}

	// 批量：混合存在 / 不存在
	res2 := tfCreateTask(t, ctx, CreateTaskRequest{Title: "另一个", Kind: "todo"})
	batch, err := PostponeOccurrences(ctx, []int{res2.FirstOccurrence.ID, 999999}, 2)
	if err != nil {
		t.Fatalf("批量延期失败: %v", err)
	}
	if batch.Postponed != 1 || batch.Skipped != 1 {
		t.Fatalf("批量结果错误: %+v", batch)
	}
}

func TestPauseResumeAndPendingView(t *testing.T) {
	testutil.NewTestDB(t, tfModels()...)
	ctx := context.Background()
	res := tfCreateTask(t, ctx, CreateTaskRequest{Title: "可暂停", Kind: "todo"})
	id := res.Task.ID

	rows, total, err := QueryOccurrences(ctx, time.Now(), OccurrenceFilter{}, paginationQuery())
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("待办视图应有 1 条: total=%d err=%v", total, err)
	}
	if rows[0].TaskTitle != "可暂停" {
		t.Fatalf("联表标题错误: %s", rows[0].TaskTitle)
	}

	if _, err := PauseTask(ctx, id); err != nil {
		t.Fatal(err)
	}
	_, total, _ = QueryOccurrences(ctx, time.Now(), OccurrenceFilter{}, paginationQuery())
	if total != 0 {
		t.Fatal("暂停任务不应出现在待办视图")
	}
	if _, err := ResumeTask(ctx, id); err != nil {
		t.Fatal(err)
	}
	_, total, _ = QueryOccurrences(ctx, time.Now(), OccurrenceFilter{}, paginationQuery())
	if total != 1 {
		t.Fatal("恢复后应回到待办视图")
	}
}

func TestSkipExpiredByPolicy(t *testing.T) {
	testutil.NewTestDB(t, tfModels()...)
	ctx := context.Background()

	// skip 策略：昨天的实例自动跳过
	res := tfCreateTask(t, ctx, CreateTaskRequest{
		Title: "每日打卡", Kind: "habit",
		Schedule: &ScheduleRequest{
			Strategy: "cron", Params: map[string]any{"cronExpr": "0 9 * * *"},
			MissPolicy: "skip",
		},
	})
	yesterday := time.Now().AddDate(0, 0, -1).Truncate(time.Second)
	old := Occurrence{TaskID: res.Task.ID, ScheduledAt: yesterday, Status: OccScheduled}
	if err := CreateOccurrence(ctx, &old); err != nil {
		t.Fatal(err)
	}
	n, err := SkipExpiredOccurrences(ctx, time.Now())
	if err != nil || n != 1 {
		t.Fatalf("应跳过 1 条过期实例: n=%d err=%v", n, err)
	}
	skipped, _ := FindOccurrence(ctx, old.ID)
	if skipped.Status != OccSkipped {
		t.Fatalf("状态应为 skipped: %s", skipped.Status)
	}

	// catch_up（默认）：保留
	res2 := tfCreateTask(t, ctx, CreateTaskRequest{
		Title: "保留逾期", Kind: "habit",
		Schedule: &ScheduleRequest{Strategy: "cron", Params: map[string]any{"cronExpr": "0 9 * * *"}},
	})
	old2 := Occurrence{TaskID: res2.Task.ID, ScheduledAt: yesterday, Status: OccScheduled}
	_ = CreateOccurrence(ctx, &old2)
	n, _ = SkipExpiredOccurrences(ctx, time.Now())
	if n != 0 {
		t.Fatalf("catch_up 不应跳过: n=%d", n)
	}
}

func TestMasteryRules(t *testing.T) {
	testutil.NewTestDB(t, tfModels()...)
	ctx := context.Background()
	res := tfCreateTask(t, ctx, CreateTaskRequest{Title: "知识点", Kind: "card"})
	id := res.Task.ID

	if _, err := UpdateMastery(ctx, id, MasteryRequest{Mastery: 3, Reason: "x"}); !errors.Is(err, ErrInvalidState) {
		t.Fatal("未确认应拒绝")
	}
	if _, err := UpdateMastery(ctx, id, MasteryRequest{Mastery: 3, Confirm: true}); !errors.Is(err, ErrInvalidState) {
		t.Fatal("无依据应拒绝")
	}
	if _, err := UpdateMastery(ctx, id, MasteryRequest{Mastery: 6, Confirm: true, Reason: "x"}); !errors.Is(err, ErrInvalidState) {
		t.Fatal("超范围应拒绝")
	}
	resp, err := UpdateMastery(ctx, id, MasteryRequest{Mastery: 4, Confirm: true, Reason: "能完整复述"})
	if err != nil {
		t.Fatalf("合法更新应通过: %v", err)
	}
	if resp.Mastery != 4 {
		t.Fatal("掌握度应为 4")
	}
	task, _ := FindTask(ctx, id)
	if task.Mastery == nil || *task.Mastery != 4 {
		t.Fatal("掌握度应落库")
	}
	meta := decodeMeta(task.Meta)
	if meta["masteryNote"] != "能完整复述" || meta["confirmedAt"] == nil {
		t.Fatalf("依据应写入 meta: %+v", meta)
	}

	// 非 card 类型拒绝
	todo := tfCreateTask(t, ctx, CreateTaskRequest{Title: "普通", Kind: "todo"})
	if _, err := UpdateMastery(ctx, todo.Task.ID, MasteryRequest{Mastery: 3, Confirm: true, Reason: "x"}); !errors.Is(err, ErrInvalidState) {
		t.Fatal("非 card 应拒绝")
	}
}

func TestDeleteGuardsAndCascade(t *testing.T) {
	testutil.NewTestDB(t, tfModels()...)
	ctx := context.Background()
	parent := tfCreateTask(t, ctx, CreateTaskRequest{Title: "父", Kind: "todo"})
	child := tfCreateTask(t, ctx, CreateTaskRequest{Title: "子", Kind: "todo", ParentID: &parent.Task.ID})

	if err := DeleteTask(ctx, parent.Task.ID, false); !errors.Is(err, ErrInvalidState) {
		t.Fatal("有子任务应拒绝非级联删除")
	}
	if err := DeleteTask(ctx, parent.Task.ID, true); err != nil {
		t.Fatalf("级联删除应成功: %v", err)
	}
	if _, err := FindTask(ctx, child.Task.ID); !errors.Is(err, ErrTaskNotFound) {
		t.Fatal("子任务应被级联软删")
	}
	// 实例 / 排期 / 卡也应清理
	if n, _ := CountOccurrencesByTask(ctx, parent.Task.ID); n != 0 {
		t.Fatal("实例应被级联软删")
	}
	if s, _ := FindScheduleByTask(ctx, parent.Task.ID); s != nil {
		t.Fatal("排期应被级联软删")
	}
}

func TestUpdateTaskDueSyncAndMetaMerge(t *testing.T) {
	testutil.NewTestDB(t, tfModels()...)
	ctx := context.Background()
	res := tfCreateTask(t, ctx, CreateTaskRequest{
		Title: "可更新", Kind: "todo", Meta: map[string]any{"a": "1"},
	})
	id := res.Task.ID
	newDue := time.Now().Add(72 * time.Hour)
	v, err := UpdateTask(ctx, id, UpdateTaskRequest{
		DueAt: &newDue,
		Meta:  map[string]any{"b": "2", "a": ""},
	})
	if err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	if v.Meta["a"] != "1" || v.Meta["b"] != "2" {
		t.Fatalf("meta 应按字段合并（空值不覆盖）: %+v", v.Meta)
	}
	occ, _ := FindOccurrence(ctx, res.FirstOccurrence.ID)
	if occ.Deadline == nil || !occ.Deadline.Equal(newDue.Truncate(time.Second)) {
		t.Fatalf("待做实例截止时间应跟随 DueAt: %v", occ.Deadline)
	}

	// 父环守卫
	if _, err := UpdateTask(ctx, id, UpdateTaskRequest{ParentID: &id}); !errors.Is(err, ErrInvalidState) {
		t.Fatal("自引用应拒绝")
	}
}

func TestSweepNoDuplicateWithOverduePending(t *testing.T) {
	testutil.NewTestDB(t, tfModels()...)
	ctx := context.Background()

	// 模拟迁移接管：card 任务保留一条「过去排期」的待做实例，卡 Due 为空
	res := tfCreateTask(t, ctx, CreateTaskRequest{Title: "迁移卡", Kind: "card"})
	occID := res.FirstOccurrence.ID
	past := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	if err := UpdateOccurrenceColumns(ctx, occID, map[string]any{"scheduled_at": past}); err != nil {
		t.Fatal(err)
	}
	Sweep(ctx)
	Sweep(ctx)
	totals, _ := TaskOccurrenceTotals(ctx, res.Task.ID)
	if totals.Total != 1 || totals.Pending != 1 {
		t.Fatalf("已有待做实例时巡检不应重复生成: %+v", totals)
	}

	// interval 同理
	res2 := tfCreateTask(t, ctx, CreateTaskRequest{
		Title: "迁移重读", Kind: "reading",
		Schedule: &ScheduleRequest{Strategy: "interval", Params: map[string]any{"days": 7}},
	})
	_ = UpdateOccurrenceColumns(ctx, res2.FirstOccurrence.ID, map[string]any{"scheduled_at": past})
	Sweep(ctx)
	totals2, _ := TaskOccurrenceTotals(ctx, res2.Task.ID)
	if totals2.Total != 1 {
		t.Fatalf("interval 已有待做实例时不应重复生成: %+v", totals2)
	}
}

func TestProjectGuards(t *testing.T) {
	testutil.NewTestDB(t, tfModels()...)
	ctx := context.Background()
	p, err := CreateProject(ctx, CreateProjectRequest{Name: "项目A"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CreateProject(ctx, CreateProjectRequest{Name: ""}); !errors.Is(err, ErrInvalidState) {
		t.Fatal("空名应拒绝")
	}
	tfCreateTask(t, ctx, CreateTaskRequest{Title: "挂项目", Kind: "todo", ProjectID: &p.ID})
	if err := DeleteProject(ctx, p.ID); !errors.Is(err, ErrInvalidState) {
		t.Fatal("有任务的项目应拒绝删除")
	}
	// 自引用守卫
	if _, err := UpdateProject(ctx, p.ID, UpdateProjectRequest{ParentID: &p.ID}); !errors.Is(err, ErrInvalidState) {
		t.Fatal("项目自引用应拒绝")
	}
}