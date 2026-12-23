package taskplan

import (
	"context"
	"errors"
	"testing"
	"time"

	"chaos-go/internal/framework/testutil"

	"gorm.io/gorm"
)

func tpCreatePlan(t *testing.T, db *gorm.DB, p TaskPlan) *TaskPlan {
	t.Helper()
	if p.Name == "" {
		p.Name = "计划"
	}
	if p.Status == "" {
		p.Status = TaskPlanStatusStarted
	}
	if p.PlanType == "" {
		p.PlanType = TaskPlanTypeTodo
	}
	if err := db.Create(&p).Error; err != nil {
		t.Fatalf("create plan: %v", err)
	}
	return &p
}

func tpCreateTask(t *testing.T, db *gorm.DB, task Task) *Task {
	t.Helper()
	if task.Status == "" {
		task.Status = TaskStatusActive
	}
	if err := db.Create(&task).Error; err != nil {
		t.Fatalf("create task: %v", err)
	}
	return &task
}

func tpTaskCount(t *testing.T, db *gorm.DB, planID int, status TaskStatus) int64 {
	t.Helper()
	var c int64
	if err := db.Model(&Task{}).Where("plan_id = ? AND status = ?", planID, status).Count(&c).Error; err != nil {
		t.Fatalf("count tasks: %v", err)
	}
	return c
}

func TestSweepScheduledPlansCreateAndDedup(t *testing.T) {
	db := testutil.NewTestDB(t, &TaskPlan{}, &Task{})
	now := time.Now()

	cronExpr := "*/5 * * * *"
	cronPlan := tpCreatePlan(t, db, TaskPlan{
		Name: "cron-empty", PlanType: TaskPlanTypeCron, Status: TaskPlanStatusStarted, CronExpr: &cronExpr,
	})
	suspendedPlan := tpCreatePlan(t, db, TaskPlan{
		Name: "cron-suspended", PlanType: TaskPlanTypeCron, Status: TaskPlanStatusStarted,
		CronExpr: &cronExpr, IsSuspended: true,
	})
	badCron := strPtr("not a cron")
	badExprPlan := tpCreatePlan(t, db, TaskPlan{
		Name: "cron-bad", PlanType: TaskPlanTypeCron, Status: TaskPlanStatusStarted, CronExpr: badCron,
	})
	emptyCron := ""
	emptyExprPlan := tpCreatePlan(t, db, TaskPlan{
		Name: "cron-noexpr", PlanType: TaskPlanTypeCron, Status: TaskPlanStatusStarted, CronExpr: &emptyCron,
	})
	upcomingPlan := tpCreatePlan(t, db, TaskPlan{
		Name: "cron-upcoming", PlanType: TaskPlanTypeCron, Status: TaskPlanStatusStarted, CronExpr: &cronExpr,
	})
	future := now.Add(time.Hour)
	tpCreateTask(t, db, Task{
		PlanID: upcomingPlan.ID, Status: TaskStatusActive, StartedAt: &future,
	})
	// 有历史任务（无活动任务）的 cron 计划：应基于上次 started_at 继续排期
	historicalPlan := tpCreatePlan(t, db, TaskPlan{
		Name: "cron-history", PlanType: TaskPlanTypeCron, Status: TaskPlanStatusStarted, CronExpr: &cronExpr,
	})
	past := now.Add(-10 * time.Minute)
	tpCreateTask(t, db, Task{
		PlanID: historicalPlan.ID, Status: TaskStatusDone, StartedAt: &past, CompletedAt: &past,
	})

	intervalPlan := tpCreatePlan(t, db, TaskPlan{
		Name: "interval-empty", PlanType: TaskPlanTypeInterval, Status: TaskPlanStatusStarted,
		IntervalDays: intPtr(1),
	})
	intervalBusy := tpCreatePlan(t, db, TaskPlan{
		Name: "interval-busy", PlanType: TaskPlanTypeInterval, Status: TaskPlanStatusStarted,
	})
	busyTask := tpCreateTask(t, db, Task{
		PlanID: intervalBusy.ID, Status: TaskStatusActive, StartedAt: &now,
	})

	revisitPlan := tpCreatePlan(t, db, TaskPlan{
		Name: "revisit-empty", PlanType: TaskPlanTypeRevisit, Status: TaskPlanStatusStarted,
		IntervalHour: intPtr(6),
	})
	revisitBusy := tpCreatePlan(t, db, TaskPlan{
		Name: "revisit-busy", PlanType: TaskPlanTypeRevisit, Status: TaskPlanStatusStarted,
	})
	revisitBusyTask := tpCreateTask(t, db, Task{
		PlanID: revisitBusy.ID, Status: TaskStatusActive, StartedAt: &now,
	})

	SweepScheduledTaskPlans(context.Background())

	if got := tpTaskCount(t, db, cronPlan.ID, TaskStatusActive); got != 1 {
		t.Fatalf("空 cron 计划应生成 1 条任务，得到 %d", got)
	}
	var generated Task
	if err := db.Where("plan_id = ? AND status = ?", cronPlan.ID, TaskStatusActive).First(&generated).Error; err != nil {
		t.Fatalf("读取生成任务: %v", err)
	}
	if generated.StartedAt == nil || !generated.StartedAt.After(now) || generated.Deadline == nil {
		t.Fatalf("cron 任务时间字段不正确: %+v", generated)
	}
	if generated.Deadline.Hour() != 23 || generated.Deadline.Minute() != 59 || generated.Deadline.Second() != 59 {
		t.Fatalf("cron 任务 deadline 应为当日 23:59:59，得到 %v", generated.Deadline)
	}
	if got := tpTaskCount(t, db, suspendedPlan.ID, TaskStatusActive); got != 0 {
		t.Fatalf("挂起计划不应被扫描，得到 %d", got)
	}
	if got := tpTaskCount(t, db, badExprPlan.ID, TaskStatusActive); got != 0 {
		t.Fatalf("非法 cron 不应生成任务，得到 %d", got)
	}
	if got := tpTaskCount(t, db, emptyExprPlan.ID, TaskStatusActive); got != 0 {
		t.Fatalf("空 cron 不应生成任务，得到 %d", got)
	}
	if got := tpTaskCount(t, db, upcomingPlan.ID, TaskStatusActive); got != 1 {
		t.Fatalf("已有 upcoming 任务的 cron 计划不应重复生成，得到 %d", got)
	}
	if got := tpTaskCount(t, db, historicalPlan.ID, TaskStatusActive); got != 1 {
		t.Fatalf("基于历史任务排期的 cron 应生成 1 条，得到 %d", got)
	}
	if got := tpTaskCount(t, db, intervalPlan.ID, TaskStatusActive); got != 1 {
		t.Fatalf("空 interval 计划应补 1 条任务，得到 %d", got)
	}
	if got := tpTaskCount(t, db, intervalBusy.ID, TaskStatusActive); got != 1 {
		t.Fatalf("已有活动任务的 interval 计划不应补任务，得到 %d", got)
	}
	if got := tpTaskCount(t, db, revisitPlan.ID, TaskStatusActive); got != 1 {
		t.Fatalf("空 revisit 计划应补 1 条任务，得到 %d", got)
	}
	if got := tpTaskCount(t, db, revisitBusy.ID, TaskStatusActive); got != 1 {
		t.Fatalf("已有活动任务的 revisit 计划不应补任务，得到 %d", got)
	}

	// 再次扫描不应重复生成
	SweepScheduledTaskPlans(context.Background())
	if got := tpTaskCount(t, db, cronPlan.ID, TaskStatusActive); got != 1 {
		t.Fatalf("再次扫描 cron 不应重复生成，得到 %d", got)
	}
	if got := tpTaskCount(t, db, intervalPlan.ID, TaskStatusActive); got != 1 {
		t.Fatalf("再次扫描 interval 不应重复生成，得到 %d", got)
	}
	if got := tpTaskCount(t, db, revisitPlan.ID, TaskStatusActive); got != 1 {
		t.Fatalf("再次扫描 revisit 不应重复生成，得到 %d", got)
	}
	_ = busyTask
	_ = revisitBusyTask
}

func TestCreateCronTaskDedupAndRevisitHelpers(t *testing.T) {
	db := testutil.NewTestDB(t, &TaskPlan{}, &Task{})
	plan := tpCreatePlan(t, db, TaskPlan{Name: "cron", PlanType: TaskPlanTypeCron, Status: TaskPlanStatusStarted})
	at := time.Now().Add(time.Hour).Truncate(time.Second)

	first, err := createCronTask(context.Background(), plan, at)
	if err != nil {
		t.Fatalf("createCronTask: %v", err)
	}
	second, err := createCronTask(context.Background(), plan, at)
	if err != nil {
		t.Fatalf("createCronTask second: %v", err)
	}
	if first.ID == 0 || second.ID != first.ID {
		t.Fatalf("同时间点应复用已有任务: first=%+v second=%+v", first, second)
	}

	now := time.Date(2026, 12, 22, 10, 30, 15, 0, time.Local)
	if got := revisitDue(&TaskPlan{}, now); !got.Equal(now.Add(30 * 24 * time.Hour)) {
		t.Fatalf("默认重读间隔应为 30 天，得到 %v", got)
	}
	custom := &TaskPlan{IntervalDays: intPtr(2), IntervalHour: intPtr(3), IntervalMinute: intPtr(4)}
	if got := revisitDue(custom, now); !got.Equal(now.Add(2*24*time.Hour + 3*time.Hour + 4*time.Minute)) {
		t.Fatalf("自定义重读间隔计算不正确，得到 %v", got)
	}
	zero := &TaskPlan{IntervalDays: intPtr(0), IntervalHour: intPtr(0), IntervalMinute: intPtr(0)}
	if got := revisitDue(zero, now); !got.Equal(now.Add(30 * 24 * time.Hour)) {
		t.Fatalf("全 0 间隔应回退默认 30 天，得到 %v", got)
	}

	revisit := tpCreatePlan(t, db, TaskPlan{
		Name: "revisit", PlanType: TaskPlanTypeRevisit, Status: TaskPlanStatusStarted, IntervalDays: intPtr(1),
	})
	firstTask, err := generateTask(context.Background(), revisit, now, nil)
	if err != nil {
		t.Fatalf("generateTask revisit: %v", err)
	}
	if firstTask.StartedAt == nil || !firstTask.StartedAt.Equal(now) {
		t.Fatalf("首次重读任务应立即开始: %+v", firstTask)
	}
	next, err := generateRevisitTask(context.Background(), revisit, now, true)
	if err != nil {
		t.Fatalf("generateRevisitTask advance: %v", err)
	}
	if next.StartedAt == nil || !next.StartedAt.Equal(now.Add(24*time.Hour)) {
		t.Fatalf("下一次重读任务应按间隔排期: %+v", next)
	}
}

func TestCompleteCancelAndPostponeTaskBranches(t *testing.T) {
	db := testutil.NewTestDB(t, &TaskPlan{}, &Task{})
	now := time.Now()

	// todo 完成：无 nextTask
	todoPlan := tpCreatePlan(t, db, TaskPlan{Name: "todo", PlanType: TaskPlanTypeTodo})
	todoTask := tpCreateTask(t, db, Task{PlanID: todoPlan.ID, Status: TaskStatusActive, StartedAt: &now})
	view, err := CompleteTaskByID(context.Background(), todoTask.ID, nil)
	if err != nil {
		t.Fatalf("完成 todo 任务: %v", err)
	}
	if view["status"] != TaskStatus(TaskStatusDone) || view["nextTask"] != nil {
		t.Fatalf("todo 完成结果不正确: %+v", view)
	}
	if _, err := CompleteTaskByID(context.Background(), todoTask.ID, nil); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("重复完成应返回 InvalidState，得到 %v", err)
	}
	if _, err := CompleteTaskByID(context.Background(), 999999, nil); !errors.Is(err, ErrTaskNotFound) {
		t.Fatalf("不存在任务应返回 ErrTaskNotFound，得到 %v", err)
	}

	// cron 完成：生成下一条
	cronExpr := "*/10 * * * *"
	cronPlan := tpCreatePlan(t, db, TaskPlan{Name: "cron", PlanType: TaskPlanTypeCron, CronExpr: &cronExpr})
	cronTask := tpCreateTask(t, db, Task{PlanID: cronPlan.ID, Status: TaskStatusActive, StartedAt: &now})
	cronView, err := CompleteTaskByID(context.Background(), cronTask.ID, nil)
	if err != nil {
		t.Fatalf("完成 cron 任务: %v", err)
	}
	if cronView["nextTask"] == nil {
		t.Fatalf("cron 完成任务应生成下一条: %+v", cronView)
	}

	// interval 评分校验与成功路径
	intervalPlan := tpCreatePlan(t, db, TaskPlan{Name: "interval", PlanType: TaskPlanTypeInterval})
	intervalTask := tpCreateTask(t, db, Task{PlanID: intervalPlan.ID, Status: TaskStatusActive, StartedAt: &now})
	if _, err := CompleteTaskByID(context.Background(), intervalTask.ID, nil); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("interval 无评分应失败，得到 %v", err)
	}
	badRating := 0
	if _, err := CompleteTaskByID(context.Background(), intervalTask.ID, &badRating); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("interval 非法评分应失败，得到 %v", err)
	}
	highRating := 5
	if _, err := CompleteTaskByID(context.Background(), intervalTask.ID, &highRating); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("interval 越界评分应失败，得到 %v", err)
	}
	goodRating := 3
	intView, err := CompleteTaskByID(context.Background(), intervalTask.ID, &goodRating)
	if err != nil {
		t.Fatalf("interval 完成任务: %v", err)
	}
	if intView["nextTask"] == nil {
		t.Fatalf("interval 完成应生成下一条: %+v", intView)
	}
	var updatedInterval TaskPlan
	if err := db.First(&updatedInterval, intervalPlan.ID).Error; err != nil {
		t.Fatalf("读取 interval 计划: %v", err)
	}
	if updatedInterval.FsrsReps < 1 || updatedInterval.FsrsLastReviewAt == nil {
		t.Fatalf("interval 完成应更新 FSRS 状态: %+v", updatedInterval)
	}

	// revisit 完成：按固定间隔生成下一条
	revisitPlan := tpCreatePlan(t, db, TaskPlan{
		Name: "revisit", PlanType: TaskPlanTypeRevisit, IntervalDays: intPtr(2),
	})
	revisitTask := tpCreateTask(t, db, Task{PlanID: revisitPlan.ID, Status: TaskStatusActive, StartedAt: &now})
	revisitView, err := CompleteTaskByID(context.Background(), revisitTask.ID, nil)
	if err != nil {
		t.Fatalf("完成 revisit 任务: %v", err)
	}
	if revisitView["nextTask"] == nil {
		t.Fatalf("revisit 完成应生成下一条: %+v", revisitView)
	}

	// 挂起计划完成：不生成下一条
	suspendedCron := tpCreatePlan(t, db, TaskPlan{
		Name: "cron-suspended", PlanType: TaskPlanTypeCron, CronExpr: &cronExpr, IsSuspended: true,
	})
	suspendedTask := tpCreateTask(t, db, Task{PlanID: suspendedCron.ID, Status: TaskStatusActive, StartedAt: &now})
	suspView, err := CompleteTaskByID(context.Background(), suspendedTask.ID, nil)
	if err != nil {
		t.Fatalf("完成挂起计划任务: %v", err)
	}
	if suspView["nextTask"] != nil {
		t.Fatalf("挂起计划不应生成下一条: %+v", suspView)
	}

	// 取消任务边界
	if _, err := CancelTaskByID(context.Background(), 999999); !errors.Is(err, ErrTaskNotFound) {
		t.Fatalf("取消不存在任务应返回 ErrTaskNotFound，得到 %v", err)
	}
	cancelledTask := tpCreateTask(t, db, Task{PlanID: cronPlan.ID, Status: TaskStatusCancelled, StartedAt: &now})
	if _, err := CancelTaskByID(context.Background(), cancelledTask.ID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("取消已取消任务应返回 InvalidState，得到 %v", err)
	}
	todoActive := tpCreateTask(t, db, Task{PlanID: todoPlan.ID, Status: TaskStatusActive, StartedAt: &now})
	if _, err := CancelTaskByID(context.Background(), todoActive.ID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("todo 任务不支持取消，得到 %v", err)
	}
	cronActive := tpCreateTask(t, db, Task{PlanID: cronPlan.ID, Status: TaskStatusActive, StartedAt: &now})
	cancelView, err := CancelTaskByID(context.Background(), cronActive.ID)
	if err != nil {
		t.Fatalf("取消 cron 任务: %v", err)
	}
	if cancelView["status"] != TaskStatus(TaskStatusCancelled) || cancelView["nextTask"] == nil {
		t.Fatalf("取消 cron 任务结果不正确: %+v", cancelView)
	}

	// computePostponeUpdates 各分支
	deadline := now.Add(24 * time.Hour)
	delayTask := Task{PlanID: todoPlan.ID, Status: TaskStatusActive, StartedAt: &now, Deadline: &deadline}
	updates, ok, reason := computePostponeUpdates(context.Background(), &delayTask, 2)
	if !ok || len(updates) != 2 || reason != "" {
		t.Fatalf("todo 延期应同时平移 started_at/deadline: ok=%v updates=%+v reason=%q", ok, updates, reason)
	}
	if got := updates["started_at"].(time.Time); !got.Equal(now.Add(48 * time.Hour)) {
		t.Fatalf("started_at 平移不正确: %v", got)
	}
	if got := updates["deadline"].(time.Time); !got.Equal(deadline.Add(48 * time.Hour)) {
		t.Fatalf("deadline 平移不正确: %v", got)
	}
	doneTask := Task{PlanID: todoPlan.ID, Status: TaskStatusDone}
	if _, ok, reason := computePostponeUpdates(context.Background(), &doneTask, 1); ok || reason != "任务已完成或已取消" {
		t.Fatalf("已完成任务延期应失败，得到 ok=%v reason=%q", ok, reason)
	}
	missingPlanTask := Task{PlanID: 999999, Status: TaskStatusActive}
	if _, ok, reason := computePostponeUpdates(context.Background(), &missingPlanTask, 1); ok || reason != "所属任务计划不存在" {
		t.Fatalf("计划不存在延期应失败，得到 ok=%v reason=%q", ok, reason)
	}
	cronPostpone := Task{PlanID: cronPlan.ID, Status: TaskStatusActive, StartedAt: &now}
	if _, ok, reason := computePostponeUpdates(context.Background(), &cronPostpone, 1); ok || reason != "仅待办、间隔和重读类型任务支持延期" {
		t.Fatalf("cron 延期应失败，得到 ok=%v reason=%q", ok, reason)
	}
	noTime := Task{PlanID: todoPlan.ID, Status: TaskStatusActive}
	if _, ok, reason := computePostponeUpdates(context.Background(), &noTime, 1); ok || reason != "任务没有可延期的时间" {
		t.Fatalf("无时间任务延期应失败，得到 ok=%v reason=%q", ok, reason)
	}

	// PostponeTaskByID 成功写库与失败分支
	toPostpone := tpCreateTask(t, db, Task{
		PlanID: todoPlan.ID, Status: TaskStatusActive, StartedAt: &now, Deadline: &deadline,
	})
	if err := PostponeTaskByID(context.Background(), toPostpone.ID, 1); err != nil {
		t.Fatalf("PostponeTaskByID: %v", err)
	}
	var reloaded Task
	if err := db.First(&reloaded, toPostpone.ID).Error; err != nil {
		t.Fatalf("读取延期任务: %v", err)
	}
	if reloaded.StartedAt == nil || !reloaded.StartedAt.Equal(now.Add(24*time.Hour)) {
		t.Fatalf("延期未写库: %+v", reloaded)
	}
	if err := PostponeTaskByID(context.Background(), doneTask.ID, 1); !errors.Is(err, ErrTaskNotFound) {
		t.Fatalf("延期不存在任务应返回 ErrTaskNotFound，得到 %v", err)
	}
	doneWithDB := tpCreateTask(t, db, Task{PlanID: todoPlan.ID, Status: TaskStatusDone, StartedAt: &now})
	if err := PostponeTaskByID(context.Background(), doneWithDB.ID, 1); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("延期已完成任务应返回 InvalidState，得到 %v", err)
	}

	// PostponeTasks 混合结果
	res, err := PostponeTasks(context.Background(), []int{toPostpone.ID, 999999, doneWithDB.ID}, 1)
	if err != nil {
		t.Fatalf("PostponeTasks: %v", err)
	}
	if res.Postponed != 1 || res.Skipped != 2 || len(res.Results) != 3 {
		t.Fatalf("批量延期结果不正确: %+v", res)
	}
	if res.Results[1].Reason != "任务不存在" || res.Results[2].Reason != "任务已完成或已取消" {
		t.Fatalf("批量延期跳过原因不正确: %+v", res.Results)
	}
}

func TestPlanServiceLifecycleBranches(t *testing.T) {
	db := testutil.NewTestDB(t, &TaskPlan{}, &Task{})
	now := time.Now()

	// UpdatePlan
	if _, err := UpdatePlan(context.Background(), 999999, UpdatePlanRequest{PlanType: TaskPlanTypeTodo}); !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf("更新不存在计划应返回 ErrPlanNotFound，得到 %v", err)
	}
	neg := -1
	plan := tpCreatePlan(t, db, TaskPlan{Name: "p", PlanType: TaskPlanTypeTodo, Status: TaskPlanStatusCreated})
	if _, err := UpdatePlan(context.Background(), plan.ID, UpdatePlanRequest{
		PlanType: TaskPlanTypeTodo, IntervalDays: &neg,
	}); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("负间隔应返回 InvalidState，得到 %v", err)
	}
	updated, err := UpdatePlan(context.Background(), plan.ID, UpdatePlanRequest{
		Name: strPtr("改名"), PlanType: TaskPlanTypeCron, OrderNum: intPtr(3), Priority: intPtr(2),
		Remark: strPtr("备注"), Link: strPtr("https://example.com"), CronExpr: strPtr("*/5 * * * *"),
		IntervalDays: intPtr(1), IntervalHour: intPtr(2), IntervalMinute: intPtr(3),
	})
	if err != nil {
		t.Fatalf("UpdatePlan: %v", err)
	}
	if updated.Name != "改名" || updated.PlanType != TaskPlanTypeCron || updated.OrderNum != 3 ||
		updated.Priority != 2 || updated.Remark == nil || updated.Link == nil || updated.CronExpr == nil ||
		updated.IntervalDays == nil || updated.IntervalHour == nil || updated.IntervalMinute == nil || updated.ParentID != nil {
		t.Fatalf("UpdatePlan 字段未生效: %+v", updated)
	}

	// StartPlan 边界
	if _, err := StartPlan(context.Background(), 999999); !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf("开启不存在计划应失败，得到 %v", err)
	}
	completed := tpCreatePlan(t, db, TaskPlan{Name: "done", Status: TaskPlanStatusCompleted})
	if _, err := StartPlan(context.Background(), completed.ID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("已完成计划不可开启，得到 %v", err)
	}
	suspended := tpCreatePlan(t, db, TaskPlan{Name: "susp", Status: TaskPlanStatusCreated, IsSuspended: true})
	if _, err := StartPlan(context.Background(), suspended.ID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("挂起计划不可开启，得到 %v", err)
	}
	startMe := tpCreatePlan(t, db, TaskPlan{Name: "start", Status: TaskPlanStatusCreated})
	state, err := StartPlan(context.Background(), startMe.ID)
	if err != nil {
		t.Fatalf("StartPlan: %v", err)
	}
	if state.Status != TaskPlanStatusStarted || state.FirstTask == nil {
		t.Fatalf("StartPlan 应生成首个任务: %+v", state)
	}
	// 已有活动任务时再次 start 不重复生成
	state2, err := StartPlan(context.Background(), startMe.ID)
	if err != nil {
		t.Fatalf("再次 StartPlan: %v", err)
	}
	if state2.FirstTask != nil {
		t.Fatalf("已有活动任务不应重复生成: %+v", state2)
	}

	// CompletePlan / ArchivePlan 边界
	if _, err := CompletePlan(context.Background(), 999999); !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf("完成不存在计划应失败，得到 %v", err)
	}
	if _, err := CompletePlan(context.Background(), plan.ID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("created 计划不可完成，得到 %v", err)
	}
	completing := tpCreatePlan(t, db, TaskPlan{Name: "completing", Status: TaskPlanStatusStarted})
	active := tpCreateTask(t, db, Task{PlanID: completing.ID, Status: TaskStatusActive, StartedAt: &now})
	completedPlan, err := CompletePlan(context.Background(), completing.ID)
	if err != nil {
		t.Fatalf("CompletePlan: %v", err)
	}
	if completedPlan.Status != TaskPlanStatusCompleted {
		t.Fatalf("CompletePlan 状态不正确: %+v", completedPlan)
	}
	var activeAfter Task
	if err := db.First(&activeAfter, active.ID).Error; err != nil {
		t.Fatalf("读取任务: %v", err)
	}
	if activeAfter.Status != TaskStatusDone || activeAfter.CompletedAt == nil {
		t.Fatalf("计划完成后活动任务应关闭: %+v", activeAfter)
	}
	if _, err := ArchivePlan(context.Background(), 999999); !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf("归档不存在计划应失败，得到 %v", err)
	}
	if _, err := ArchivePlan(context.Background(), plan.ID); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("非 completed 计划不可归档，得到 %v", err)
	}
	archived, err := ArchivePlan(context.Background(), completing.ID)
	if err != nil || archived.Status != TaskPlanStatusArchived {
		t.Fatalf("ArchivePlan 失败: %+v err=%v", archived, err)
	}

	// DeletePlan 非级联守卫与成功
	parent := tpCreatePlan(t, db, TaskPlan{Name: "parent", Status: TaskPlanStatusStarted})
	tpCreatePlan(t, db, TaskPlan{Name: "child", ParentID: &parent.ID, Status: TaskPlanStatusStarted})
	if _, err := DeletePlan(context.Background(), parent.ID, false); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("存在子计划时非级联删除应失败，得到 %v", err)
	}
	withTask := tpCreatePlan(t, db, TaskPlan{Name: "with-task", Status: TaskPlanStatusStarted})
	tpCreateTask(t, db, Task{PlanID: withTask.ID, Status: TaskStatusActive, StartedAt: &now})
	if _, err := DeletePlan(context.Background(), withTask.ID, false); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("存在活动任务时非级联删除应失败，得到 %v", err)
	}
	clean := tpCreatePlan(t, db, TaskPlan{Name: "clean", Status: TaskPlanStatusStarted})
	delResp, err := DeletePlan(context.Background(), clean.ID, false)
	if err != nil {
		t.Fatalf("DeletePlan clean: %v", err)
	}
	if delResp.DeletedPlanCount != nil || delResp.Cascade {
		t.Fatalf("非级联删除响应不正确: %+v", delResp)
	}
	if _, err := DeletePlan(context.Background(), 999999, false); !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf("删除不存在计划应失败，得到 %v", err)
	}

	// 级联删除计数
	cascadeParent := tpCreatePlan(t, db, TaskPlan{Name: "cascade-parent", Status: TaskPlanStatusStarted})
	cascadeChild := tpCreatePlan(t, db, TaskPlan{Name: "cascade-child", ParentID: &cascadeParent.ID, Status: TaskPlanStatusStarted})
	tpCreateTask(t, db, Task{PlanID: cascadeChild.ID, Status: TaskStatusActive, StartedAt: &now})
	cascadeResp, err := DeletePlan(context.Background(), cascadeParent.ID, true)
	if err != nil {
		t.Fatalf("DeletePlan cascade: %v", err)
	}
	if cascadeResp.DeletedPlanCount == nil || *cascadeResp.DeletedPlanCount != 2 {
		t.Fatalf("级联删除计数应为 2: %+v", cascadeResp)
	}
	if got := tpTaskCount(t, db, cascadeChild.ID, TaskStatusActive); got != 0 {
		t.Fatalf("级联删除应清理子计划任务，剩余 %d", got)
	}

	// BatchUpdatePlans 分支与后代更新
	if err := BatchUpdatePlans(context.Background(), 999999, nil, intPtr(1)); !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf("批量更新不存在计划应失败，得到 %v", err)
	}
	batchRoot := tpCreatePlan(t, db, TaskPlan{Name: "batch-root", Status: TaskPlanStatusStarted, Priority: 5})
	batchChild := tpCreatePlan(t, db, TaskPlan{Name: "batch-child", ParentID: &batchRoot.ID, Status: TaskPlanStatusStarted, Priority: 5})
	badType := TaskPlanType("bogus")
	if err := BatchUpdatePlans(context.Background(), batchRoot.ID, &badType, nil); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("非法类型应失败，得到 %v", err)
	}
	if err := BatchUpdatePlans(context.Background(), batchRoot.ID, nil, intPtr(-1)); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("负优先级应失败，得到 %v", err)
	}
	if err := BatchUpdatePlans(context.Background(), batchRoot.ID, nil, nil); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("未提供任何字段应失败，得到 %v", err)
	}
	cronType := TaskPlanTypeCron
	if err := BatchUpdatePlans(context.Background(), batchRoot.ID, &cronType, intPtr(9)); err != nil {
		t.Fatalf("BatchUpdatePlans: %v", err)
	}
	var br, bc TaskPlan
	if err := db.First(&br, batchRoot.ID).Error; err != nil {
		t.Fatalf("读取 root: %v", err)
	}
	if err := db.First(&bc, batchChild.ID).Error; err != nil {
		t.Fatalf("读取 child: %v", err)
	}
	if br.PlanType != TaskPlanTypeCron || br.Priority != 9 || bc.PlanType != TaskPlanTypeCron || bc.Priority != 9 {
		t.Fatalf("批量更新未覆盖后代: root=%+v child=%+v", br, bc)
	}

	// PlanTasks / FetchPlanRaw
	if _, err := PlanTasks(context.Background(), 999999); !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf("PlanTasks 不存在计划应失败，得到 %v", err)
	}
	tasksPlan := tpCreatePlan(t, db, TaskPlan{Name: "tasks", Status: TaskPlanStatusStarted})
	tpCreateTask(t, db, Task{PlanID: tasksPlan.ID, Status: TaskStatusActive, StartedAt: &now})
	tpCreateTask(t, db, Task{PlanID: tasksPlan.ID, Status: TaskStatusDone, StartedAt: &now})
	tasks, err := PlanTasks(context.Background(), tasksPlan.ID)
	if err != nil || len(tasks) != 2 {
		t.Fatalf("PlanTasks 应返回 2 条任务: len=%d err=%v", len(tasks), err)
	}
	if _, err := FetchPlanRaw(context.Background(), 999999); !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf("FetchPlanRaw 不存在计划应失败，得到 %v", err)
	}
	noRaw := tpCreatePlan(t, db, TaskPlan{Name: "no-raw", Status: TaskPlanStatusStarted})
	if _, err := FetchPlanRaw(context.Background(), noRaw.ID); !errors.Is(err, ErrNoRawLink) {
		t.Fatalf("无 raw_link 应返回 ErrNoRawLink，得到 %v", err)
	}
	emptyRaw := ""
	emptyRawPlan := tpCreatePlan(t, db, TaskPlan{Name: "empty-raw", Status: TaskPlanStatusStarted, RawLink: &emptyRaw})
	if _, err := FetchPlanRaw(context.Background(), emptyRawPlan.ID); !errors.Is(err, ErrNoRawLink) {
		t.Fatalf("空 raw_link 应返回 ErrNoRawLink，得到 %v", err)
	}
}

func TestStatsServiceAndScoreContext(t *testing.T) {
	db := testutil.NewTestDB(t, &TaskPlan{}, &Task{})
	today := todayStart()
	now := time.Now()

	// 空数据
	emptyDaily, err := DailyStats(context.Background(), 2)
	if err != nil || len(emptyDaily) != 3 {
		t.Fatalf("空 DailyStats 应返回 3 个点: len=%d err=%v", len(emptyDaily), err)
	}
	for _, p := range emptyDaily {
		if p.Count != 0 {
			t.Fatalf("空数据计数应为 0: %+v", p)
		}
	}
	// 空 rootName 默认查询不到根计划
	emptyContrib, err := BuildContributionStats(context.Background(), 0, "")
	if err != nil || emptyContrib.RootName != "" || len(emptyContrib.Items) != 0 {
		t.Fatalf("无根计划贡献统计不正确: %+v err=%v", emptyContrib, err)
	}

	// 有数据：suspended 计划不计入统计
	root := tpCreatePlan(t, db, TaskPlan{Name: "每日任务", Status: TaskPlanStatusStarted})
	child1 := tpCreatePlan(t, db, TaskPlan{Name: "子1", ParentID: &root.ID, Status: TaskPlanStatusStarted})
	child2 := tpCreatePlan(t, db, TaskPlan{Name: "子2", ParentID: &root.ID, Status: TaskPlanStatusStarted})
	grand := tpCreatePlan(t, db, TaskPlan{Name: "孙", ParentID: &child1.ID, Status: TaskPlanStatusStarted})
	suspendedRoot := tpCreatePlan(t, db, TaskPlan{Name: "已挂起", Status: TaskPlanStatusStarted, IsSuspended: true})

	doneToday := tpCreateTask(t, db, Task{PlanID: grand.ID, Status: TaskStatusDone, StartedAt: &now, CompletedAt: &now})
	tpCreateTask(t, db, Task{PlanID: suspendedRoot.ID, Status: TaskStatusDone, StartedAt: &now, CompletedAt: &now})
	activeToday := tpCreateTask(t, db, Task{PlanID: root.ID, Status: TaskStatusActive, StartedAt: &now})
	tpCreateTask(t, db, Task{PlanID: suspendedRoot.ID, Status: TaskStatusActive, StartedAt: &now})
	_ = doneToday

	daily, err := DailyStats(context.Background(), 2)
	if err != nil || len(daily) != 3 {
		t.Fatalf("DailyStats: len=%d err=%v", len(daily), err)
	}
	if daily[2].Date != today.Format("2006-01-02") || daily[2].Count != 1 {
		t.Fatalf("今日完成计数应为 1: %+v", daily)
	}

	active1, err := ActiveStats(context.Background(), today, today)
	if err != nil || len(active1) != 1 || active1[0].Count != 1 {
		t.Fatalf("ActiveStats 今日计数应为 1: %+v err=%v", active1, err)
	}
	active2, err := ActiveStats(context.Background(), today.AddDate(0, 0, -1), today)
	if err != nil || len(active2) != 2 || active2[0].Count != 0 || active2[1].Count != 1 {
		t.Fatalf("ActiveStats 区间不正确: %+v err=%v", active2, err)
	}
	_ = activeToday

	customContrib, err := BuildContributionStats(context.Background(), 0, "不存在的根")
	if err != nil || customContrib.RootName != "" || len(customContrib.Items) != 0 {
		t.Fatalf("无匹配根计划贡献统计不正确: %+v err=%v", customContrib, err)
	}

	// 默认根名称命中，children 作为 options，孙任务归属 child1
	contrib, err := BuildContributionStats(context.Background(), 0, "")
	if err != nil {
		t.Fatalf("BuildContributionStats default: %v", err)
	}
	if contrib.RootName != "每日任务" || len(contrib.Items) != 2 {
		t.Fatalf("默认根贡献统计不正确: %+v", contrib)
	}
	byID := make(map[int]ContributionItem)
	for _, it := range contrib.Items {
		byID[it.ID] = it
	}
	if byID[child1.ID].Total != 1 || byID[child2.ID].Total != 0 || len(byID[child1.ID].Days) == 0 {
		t.Fatalf("子计划贡献统计不正确: %+v", contrib.Items)
	}

	// 按 planID 查询（父计划）
	byPlan, err := BuildContributionStats(context.Background(), root.ID, "")
	if err != nil {
		t.Fatalf("BuildContributionStats planID: %v", err)
	}
	if byPlan.RootName != root.Name || len(byPlan.Items) != 2 {
		t.Fatalf("按 planID 贡献统计不正确: %+v", byPlan)
	}
	// 挂起计划不可查询
	if _, err := BuildContributionStats(context.Background(), suspendedRoot.ID, ""); !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf("挂起计划贡献统计应返回 ErrPlanNotFound，得到 %v", err)
	}
	// 无子计划的根：自身作为 option，counts 走 owner 包含自身
	leaf := tpCreatePlan(t, db, TaskPlan{Name: "叶子根", Status: TaskPlanStatusStarted})
	leafTask := tpCreateTask(t, db, Task{PlanID: leaf.ID, Status: TaskStatusDone, StartedAt: &now, CompletedAt: &now})
	_ = leafTask
	leafContrib, err := BuildContributionStats(context.Background(), leaf.ID, "")
	if err != nil || len(leafContrib.Items) != 1 || leafContrib.Items[0].Total != 1 {
		t.Fatalf("叶子根贡献统计不正确: %+v err=%v", leafContrib, err)
	}

	// buildScoreContext
	if ctx := buildScoreContext(context.Background(), 999999); ctx != nil {
		t.Fatalf("不存在计划应返回 nil 上下文: %+v", ctx)
	}
	reviewAt := now.Add(-2 * time.Hour)
	ctxPlan := tpCreatePlan(t, db, TaskPlan{
		Name: "复习计划", Status: TaskPlanStatusStarted,
		FsrsReps: 3, FsrsDifficulty: 5.5, FsrsStability: 8.5, FsrsLapses: 1,
		FsrsLastReviewAt: &reviewAt,
	})
	remark := `{"answer":"a","ai":{"coverage":80,"suggestedRating":3,"points":[{"text":"k","covered":true}]}}`
	recent := now.Add(-time.Minute)
	tpCreateTask(t, db, Task{PlanID: ctxPlan.ID, Status: TaskStatusDone, StartedAt: &recent, Remark: &remark})
	ctx := buildScoreContext(context.Background(), ctxPlan.ID)
	if ctx == nil || ctx.PlanName != "复习计划" || ctx.FsrsReps != 3 || ctx.FsrsDifficulty != 5.5 ||
		ctx.FsrsStability != 8.5 || ctx.FsrsLapses != 1 || ctx.LastReview == "" ||
		ctx.LastAIResult == nil || ctx.LastAIResult.Coverage != 80 || ctx.LastAIResult.SuggestedRating != 3 {
		t.Fatalf("buildScoreContext 结果不正确: %+v", ctx)
	}
	badRemark := "not-json"
	badPlan := tpCreatePlan(t, db, TaskPlan{Name: "bad-remark", Status: TaskPlanStatusStarted})
	tpCreateTask(t, db, Task{PlanID: badPlan.ID, Status: TaskStatusDone, StartedAt: &recent, Remark: &badRemark})
	if got := buildScoreContext(context.Background(), badPlan.ID); got == nil || got.LastAIResult != nil {
		t.Fatalf("非法 remark 不应解析出 AI 结果: %+v", got)
	}
}

func TestReviewPlanAndScoreReviewBranches(t *testing.T) {
	db := testutil.NewTestDB(t, &TaskPlan{}, &Task{})
	now := time.Now()

	if _, err := ReviewPlan(context.Background(), 999999, ReviewRequest{Rating: 3}); !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf("复习不存在计划应返回 ErrPlanNotFound，得到 %v", err)
	}
	if _, err := ReviewPlan(context.Background(), 999999, ReviewRequest{Rating: 0}); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("非法评分应返回 InvalidState，得到 %v", err)
	}
	donePlan := tpCreatePlan(t, db, TaskPlan{Name: "done", Status: TaskPlanStatusCompleted})
	if _, err := ReviewPlan(context.Background(), donePlan.ID, ReviewRequest{Rating: 3}); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("已完成计划不可复习，得到 %v", err)
	}
	suspPlan := tpCreatePlan(t, db, TaskPlan{Name: "susp", Status: TaskPlanStatusSuspended})
	if _, err := ReviewPlan(context.Background(), suspPlan.ID, ReviewRequest{Rating: 3}); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("挂起且无任务计划不可复习，得到 %v", err)
	}
	// created 计划无活动任务：先生成再完成
	createdTodo := tpCreatePlan(t, db, TaskPlan{Name: "created-todo", PlanType: TaskPlanTypeTodo, Status: TaskPlanStatusCreated})
	todoResp, err := ReviewPlan(context.Background(), createdTodo.ID, ReviewRequest{Rating: 3, Answer: "回忆"})
	if err != nil || todoResp.PlanID != createdTodo.ID || todoResp.NextReviewAt != nil {
		t.Fatalf("created todo 复习结果不正确: %+v err=%v", todoResp, err)
	}
	// created interval 计划无活动任务：生成后按评分推进 FSRS
	createdInterval := tpCreatePlan(t, db, TaskPlan{Name: "created-interval", PlanType: TaskPlanTypeInterval, Status: TaskPlanStatusCreated})
	intResp, err := ReviewPlan(context.Background(), createdInterval.ID, ReviewRequest{
		Rating: 4, Answer: "回答", AI: &ReviewAIResult{Coverage: 90, SuggestedRating: 4},
	})
	if err != nil || intResp.NextReviewAt == nil || intResp.FsrsReps < 1 {
		t.Fatalf("created interval 复习结果不正确: %+v err=%v", intResp, err)
	}
	var iv TaskPlan
	if err := db.First(&iv, createdInterval.ID).Error; err != nil {
		t.Fatalf("读取 interval 计划: %v", err)
	}
	if iv.FsrsReps < 1 || iv.FsrsLastReviewAt == nil {
		t.Fatalf("interval 复习应更新 FSRS: %+v", iv)
	}
	// 已有活动任务的计划复习走 FindActiveTaskForPlan 分支
	withActive := tpCreatePlan(t, db, TaskPlan{Name: "active-review", PlanType: TaskPlanTypeCron, CronExpr: strPtr("*/5 * * * *"), Status: TaskPlanStatusStarted})
	tpCreateTask(t, db, Task{PlanID: withActive.ID, Status: TaskStatusActive, StartedAt: &now})
	if _, err := ReviewPlan(context.Background(), withActive.ID, ReviewRequest{Rating: 2, Answer: "x"}); err != nil {
		t.Fatalf("活动任务复习失败: %v", err)
	}

	// ScoreReview 空原文分支无需网络
	if _, err := ScoreReview("q", "  ", "a", nil); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("空原文应返回 InvalidState，得到 %v", err)
	}
}

func TestTaskplanExtraHTTPBranches(t *testing.T) {
	testutil.NewTestDB(t, &TaskPlan{}, &Task{})
	h := newTaskplanRouter()

	var created PlanResponse
	tpCallOK(t, h, "/api/v1/task-plans/create", map[string]any{
		"name": "HTTP边界", "planType": "todo", "startedAt": time.Now().Add(-time.Hour).Format(time.RFC3339),
	}, &created)

	var tasks []Task
	tpCallOK(t, h, "/api/v1/task-plans/listTasks", map[string]any{"id": created.ID}, &tasks)
	if len(tasks) != 1 {
		t.Fatalf("listTasks 应返回 1 条，得到 %d", len(tasks))
	}

	// batchUpdate 非法/合法分支
	badBatch := tpCall(t, h, "/api/v1/task-plans/batchUpdate", map[string]any{"id": created.ID})
	if badBatch.Code != 40001 {
		t.Fatalf("空 batchUpdate 应返回 40001，得到 %+v", badBatch)
	}
	badBatch2 := tpCall(t, h, "/api/v1/task-plans/batchUpdate", map[string]any{"id": created.ID, "planType": "bogus"})
	if badBatch2.Code != 40001 {
		t.Fatalf("非法 planType 应返回 40001，得到 %+v", badBatch2)
	}
	goodBatch := tpCall(t, h, "/api/v1/task-plans/batchUpdate", map[string]any{"id": created.ID, "planType": "cron", "priority": 2})
	if goodBatch.Code != 0 {
		t.Fatalf("合法 batchUpdate 应成功，得到 %+v", goodBatch)
	}

	// getRaw 无 raw_link
	raw := tpCall(t, h, "/api/v1/task-plans/getRaw", map[string]any{"id": created.ID})
	if raw.Code == 0 || raw.Code != 40400 {
		t.Fatalf("无 raw_link 应返回 40400，得到 %+v", raw)
	}

	// ai review score 缺原文
	aiErr := tpCall(t, h, "/api/v1/task-plans/ai/reviewScore", map[string]any{
		"question": "q", "original": "", "answer": "a",
	})
	if aiErr.Code != 40001 {
		t.Fatalf("AI 评分缺原文应返回 40001，得到 %+v", aiErr)
	}

	// 统计与批量操作参数校验
	if out := tpCall(t, h, "/api/v1/task-plans/tasks/dailyStats?days=bad", map[string]any{}); out.Code != 40001 {
		t.Fatalf("非法 days 应返回 40001，得到 %+v", out)
	}
	if out := tpCall(t, h, "/api/v1/task-plans/tasks/activeStats?start=2026-12-10&end=2026-12-01", map[string]any{}); out.Code != 40001 {
		t.Fatalf("结束早于开始应返回 40001，得到 %+v", out)
	}
	if out := tpCall(t, h, "/api/v1/task-plans/tasks/contributionStats?planId=bad", map[string]any{}); out.Code != 40001 {
		t.Fatalf("非法 planId 应返回 40001，得到 %+v", out)
	}
	if out := tpCall(t, h, "/api/v1/task-plans/tasks/batchPostpone", map[string]any{"ids": []int{}, "days": 1}); out.Code != 40001 {
		t.Fatalf("空 ids 应返回 40001，得到 %+v", out)
	}
	if out := tpCall(t, h, "/api/v1/task-plans/tasks/complete", map[string]any{"id": 999999}); out.Code != 40400 {
		t.Fatalf("完成不存在任务应返回 40400，得到 %+v", out)
	}
}
