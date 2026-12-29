package taskplan

import (
	"context"
	"testing"
	"time"

	"chaos-go/internal/framework/testutil"
)

func TestWorkDomainPlanLifecycleHTTP(t *testing.T) {
	db := testutil.NewTestDB(t, &TaskPlan{}, &Task{})
	h := newTaskplanRouter()

	startedAt := time.Now().Add(-time.Hour).Truncate(time.Second)
	dueAt := time.Now().Add(24 * time.Hour).Truncate(time.Second)

	var created PlanResponse
	tpCallOK(t, h, "/api/v1/task-plans/create", map[string]any{
		"name":          "处理工单",
		"planType":      "todo",
		"startedAt":     startedAt.Format(time.RFC3339),
		"domain":        "work",
		"workflowState": "this_week",
		"priorityLevel": "P0",
		"dueAt":         dueAt.Format(time.RFC3339),
		"meta": map[string]any{
			"sourceType": "正式需求",
			"nextAction": "补测试",
			"blocker":    "等待评审",
			"workload":   "2h",
			"archiveRef": "T-057",
		},
	}, &created)
	if created.Domain != TaskPlanDomainWork || created.WorkflowState == nil || *created.WorkflowState != string(WorkStateThisWeek) {
		t.Fatalf("工作分域字段未生效: %+v", created)
	}
	if created.PriorityLevel == nil || *created.PriorityLevel != string(PriorityP0) || created.Priority != 9 {
		t.Fatalf("P0 应映射为数值优先级 9: %+v", created)
	}
	if created.Status != TaskPlanStatusStarted {
		t.Fatalf("this_week 应同步为 started，得到 %s", created.Status)
	}
	if created.DueAt == nil || !created.DueAt.Equal(dueAt) {
		t.Fatalf("dueAt 未保存: %+v", created.DueAt)
	}
	if created.Meta == nil || created.Meta.SourceType != "正式需求" || created.Meta.NextAction != "补测试" || created.Meta.ArchiveRef != "T-057" {
		t.Fatalf("meta 未保存: %+v", created.Meta)
	}
	if created.FirstTask == nil || len(created.FirstTask) == 0 {
		t.Fatalf("todo 计划应生成首个任务")
	}

	var firstTask Task
	if err := db.Where("plan_id = ?", created.ID).First(&firstTask).Error; err != nil {
		t.Fatalf("读取首个任务失败: %v", err)
	}
	if firstTask.Deadline == nil || !firstTask.Deadline.Equal(dueAt) {
		t.Fatalf("首个任务的 deadline 应取计划 dueAt: %+v", firstTask.Deadline)
	}

	var pending struct {
		List       []PendingTask `json:"list"`
		Pagination struct {
			Total int64 `json:"total"`
		} `json:"pagination"`
	}
	tpCallOK(t, h, "/api/v1/task-plans/tasks/pending?domain=work&workflowState=this_week&priorityLevel=P0", map[string]any{}, &pending)
	if pending.Pagination.Total != 1 || len(pending.List) != 1 {
		t.Fatalf("按工作分域/状态/优先级筛选应命中 1 条: %+v", pending)
	}
	item := pending.List[0]
	if item.Domain != TaskPlanDomainWork || item.WorkflowState == nil || *item.WorkflowState != string(WorkStateThisWeek) {
		t.Fatalf("pending 应带分域字段: %+v", item)
	}
	if item.PriorityLevel == nil || *item.PriorityLevel != string(PriorityP0) || item.DueAt == nil || item.Meta == nil || item.Meta.ArchiveRef != "T-057" {
		t.Fatalf("pending 应带优先级/期望完成/meta: %+v", item)
	}

	tpCallOK(t, h, "/api/v1/task-plans/tasks/pending?domain=learning", map[string]any{}, &pending)
	if pending.Pagination.Total != 0 {
		t.Fatalf("learning 分域不应包含工作待办: %+v", pending)
	}

	var workList []TaskPlan
	tpCallOK(t, h, "/api/v1/task-plans/list?domain=work", map[string]any{}, &workList)
	if len(workList) != 1 || workList[0].ID != created.ID {
		t.Fatalf("按 domain=work 列表筛选不正确: %+v", workList)
	}
	var learningList []TaskPlan
	tpCallOK(t, h, "/api/v1/task-plans/list?domain=learning", map[string]any{}, &learningList)
	if len(learningList) != 0 {
		t.Fatalf("domain=learning 不应返回工作列表: %+v", learningList)
	}

	// 无效分域字段应被拒绝
	for _, tc := range []struct {
		name string
		body map[string]any
	}{
		{"invalid domain", map[string]any{"name": "x", "planType": "todo", "startedAt": startedAt.Format(time.RFC3339), "domain": "unknown"}},
		{"invalid work state", map[string]any{"name": "x", "planType": "todo", "startedAt": startedAt.Format(time.RFC3339), "domain": "work", "workflowState": "bogus"}},
		{"invalid priority level", map[string]any{"name": "x", "planType": "todo", "startedAt": startedAt.Format(time.RFC3339), "domain": "work", "priorityLevel": "P9"}},
		{"priority on learning", map[string]any{"name": "x", "planType": "todo", "startedAt": startedAt.Format(time.RFC3339), "domain": "learning", "priorityLevel": "P1"}},
		{"learning meta on work", map[string]any{"name": "x", "planType": "todo", "startedAt": startedAt.Format(time.RFC3339), "domain": "work", "meta": map[string]any{"topic": "x"}}},
		{"work meta on general", map[string]any{"name": "x", "planType": "todo", "startedAt": startedAt.Format(time.RFC3339), "meta": map[string]any{"sourceType": "正式需求"}}},
	} {
		out := tpCall(t, h, "/api/v1/task-plans/create", tc.body)
		if out.Code == 0 {
			t.Fatalf("%s 应被拒绝，但创建成功: %+v", tc.name, out)
		}
	}

	// 只更新工作流状态，不应丢失计划类型等原字段
	var updated TaskPlan
	tpCallOK(t, h, "/api/v1/task-plans/update", map[string]any{"id": created.ID, "workflowState": "developing"}, &updated)
	if updated.WorkflowState == nil || *updated.WorkflowState != string(WorkStateDeveloping) {
		t.Fatalf("workflowState 更新失败: %+v", updated)
	}
	if updated.PlanType != TaskPlanTypeTodo || updated.Domain != TaskPlanDomainWork || updated.Priority != 9 {
		t.Fatalf("仅更新状态不应丢失类型/分域/优先级: %+v", updated)
	}

	// 更新为 done 应同步 plan completed 及活跃任务 done
	tpCallOK(t, h, "/api/v1/task-plans/update", map[string]any{"id": created.ID, "workflowState": "done"}, &updated)
	if updated.Status != TaskPlanStatusCompleted || updated.WorkflowState == nil || *updated.WorkflowState != string(WorkStateDone) {
		t.Fatalf("workflowState=done 应同步 completed: %+v", updated)
	}
	var activeCount int64
	db.Model(&Task{}).Where("plan_id = ? AND status = ?", created.ID, TaskStatusActive).Count(&activeCount)
	if activeCount != 0 {
		t.Fatalf("done 后不应残留活跃任务，实际 %d", activeCount)
	}

	// 已完成计划不可退回非终态
	out := tpCall(t, h, "/api/v1/task-plans/update", map[string]any{"id": created.ID, "workflowState": "developing"})
	if out.Code == 0 {
		t.Fatalf("已完成计划不应允许回退工作流状态")
	}
}

func TestWorkDomainCompleteAndStartHTTP(t *testing.T) {
	testutil.NewTestDB(t, &TaskPlan{}, &Task{})
	h := newTaskplanRouter()

	startedAt := time.Now().Add(-time.Hour).Format(time.RFC3339)
	var created PlanResponse
	tpCallOK(t, h, "/api/v1/task-plans/create", map[string]any{
		"name": "收件箱任务", "planType": "todo", "startedAt": startedAt, "domain": "work",
	}, &created)
	if created.WorkflowState == nil || *created.WorkflowState != string(WorkStateInbox) {
		t.Fatalf("工作分域默认应为 inbox: %+v", created)
	}
	if created.Status != TaskPlanStatusCreated {
		t.Fatalf("inbox 不应同步为 started，得到 %s", created.Status)
	}

	var state PlanStateResponse
	tpCallOK(t, h, "/api/v1/task-plans/start", map[string]any{"id": created.ID}, &state)
	if state.Status != TaskPlanStatusStarted || state.Domain != TaskPlanDomainWork {
		t.Fatalf("start 返回不正确: %+v", state)
	}

	var completed TaskPlan
	tpCallOK(t, h, "/api/v1/task-plans/complete", map[string]any{"id": created.ID}, &completed)
	if completed.Status != TaskPlanStatusCompleted || completed.WorkflowState == nil || *completed.WorkflowState != string(WorkStateDone) {
		t.Fatalf("完成工作应同步 workflowState=done: %+v", completed)
	}
}

func TestLearningDomainPlanAndMasteryHTTP(t *testing.T) {
	testutil.NewTestDB(t, &TaskPlan{}, &Task{})
	h := newTaskplanRouter()
	startedAt := time.Now().Add(-time.Hour).Format(time.RFC3339)

	var parent PlanResponse
	tpCallOK(t, h, "/api/v1/task-plans/create", map[string]any{
		"name": "学习", "planType": "todo", "startedAt": startedAt, "domain": "learning",
	}, &parent)
	if parent.WorkflowState == nil || *parent.WorkflowState != string(LearningStateQueued) {
		t.Fatalf("学习分域默认应为 queued: %+v", parent)
	}

	// 子计划不传 domain 时继承父计划分域
	var child PlanResponse
	tpCallOK(t, h, "/api/v1/task-plans/create", map[string]any{
		"name": "JVM 垃圾回收", "planType": "todo", "startedAt": startedAt, "parentId": parent.ID,
		"workflowState": "practicing",
		"meta": map[string]any{
			"topic":               "JVM GC",
			"questionRef":         "questions/2026-12-29-jvm-gc.md",
			"answerRef":           "answers/2026-12-29-jvm-gc.md",
			"analysisRef":         "analysis/daily/2026-12-29.md",
			"reviewIntervalsDays": []int{1, 3, 7, 14, 30},
		},
	}, &child)
	if child.Domain != TaskPlanDomainLearning || child.ParentID == nil || *child.ParentID != parent.ID {
		t.Fatalf("子计划应继承 learning 分域: %+v", child)
	}
	if child.WorkflowState == nil || *child.WorkflowState != string(LearningStatePracticing) || child.Status != TaskPlanStatusStarted {
		t.Fatalf("practicing 应同步 started: %+v", child)
	}
	if child.Meta == nil || child.Meta.Topic != "JVM GC" || len(child.Meta.ReviewIntervalsDays) != 5 {
		t.Fatalf("学习域 meta 未保存: %+v", child.Meta)
	}

	// 未确认不得更新掌握度
	out := tpCall(t, h, "/api/v1/task-plans/updateMastery", map[string]any{
		"id": child.ID, "mastery": 2, "analysisRef": "analysis/daily/2026-12-29.md", "confirm": false,
	})
	if out.Code == 0 {
		t.Fatalf("未人工确认不应允许更新掌握度")
	}
	// 无依据不得更新
	out = tpCall(t, h, "/api/v1/task-plans/updateMastery", map[string]any{"id": child.ID, "mastery": 2, "confirm": true})
	if out.Code == 0 {
		t.Fatalf("无依据不应允许更新掌握度")
	}
	// 越界不得更新
	out = tpCall(t, h, "/api/v1/task-plans/updateMastery", map[string]any{"id": child.ID, "mastery": 6, "reason": "x", "confirm": true})
	if out.Code == 0 {
		t.Fatalf("掌握度越界应被拒绝")
	}

	var mastery MasteryResponse
	tpCallOK(t, h, "/api/v1/task-plans/updateMastery", map[string]any{
		"id": child.ID, "mastery": 2, "analysisRef": "analysis/daily/2026-12-29.md",
		"reason": "关键点覆盖不足", "confirm": true,
	}, &mastery)
	if mastery.PlanID != child.ID || mastery.Mastery != 2 || mastery.AnalysisRef == "" || mastery.ConfirmedAt.IsZero() {
		t.Fatalf("掌握度更新返回不正确: %+v", mastery)
	}

	var got TaskPlan
	tpCallOK(t, h, "/api/v1/task-plans/get", map[string]any{"id": child.ID}, &got)
	if got.Mastery == nil || *got.Mastery != 2 {
		t.Fatalf("掌握度未落库: %+v", got.Mastery)
	}
	meta := decodePlanMeta(got.Meta)
	if meta.ConfirmedAt == nil || meta.MasteryNote != "关键点覆盖不足" || meta.AnalysisRef != "analysis/daily/2026-12-29.md" {
		t.Fatalf("掌握度依据未落库: %+v", meta)
	}

	// 待办查询可按掌握度范围过滤
	var pending struct {
		List       []PendingTask `json:"list"`
		Pagination struct {
			Total int64 `json:"total"`
		} `json:"pagination"`
	}
	tpCallOK(t, h, "/api/v1/task-plans/tasks/pending?domain=learning&masteryMax=2", map[string]any{}, &pending)
	if pending.Pagination.Total != 1 || pending.List[0].ID == 0 || pending.List[0].Mastery == nil || *pending.List[0].Mastery != 2 {
		t.Fatalf("masteryMax 筛选不正确: %+v", pending)
	}
	tpCallOK(t, h, "/api/v1/task-plans/tasks/pending?domain=learning&masteryMin=3", map[string]any{}, &pending)
	if pending.Pagination.Total != 0 {
		t.Fatalf("masteryMin=3 不应命中掌握度 2 的计划: %+v", pending)
	}

	// 工作分域不支持掌握度
	var work PlanResponse
	tpCallOK(t, h, "/api/v1/task-plans/create", map[string]any{
		"name": "工作", "planType": "todo", "startedAt": startedAt, "domain": "work",
	}, &work)
	out = tpCall(t, h, "/api/v1/task-plans/updateMastery", map[string]any{
		"id": work.ID, "mastery": 2, "reason": "x", "confirm": true,
	})
	if out.Code == 0 {
		t.Fatalf("工作分域不应允许更新掌握度")
	}
}

func TestPlanDomainDefaultsAndMetaMerge(t *testing.T) {
	testutil.NewTestDB(t, &TaskPlan{}, &Task{})
	started := time.Now()
	ctx := context.Background()

	general, err := CreatePlan(ctx, CreatePlanRequest{
		Name: "普通待办", PlanType: TaskPlanTypeTodo, StartedAt: &started,
	})
	if err != nil {
		t.Fatalf("创建默认分域计划失败: %v", err)
	}
	if general.Domain != TaskPlanDomainGeneral || general.WorkflowState != nil || general.PriorityLevel != nil {
		t.Fatalf("默认应为 general 且无分域字段: %+v", general)
	}

	work, err := CreatePlan(ctx, CreatePlanRequest{
		Name: "工作条目", PlanType: TaskPlanTypeTodo, StartedAt: &started,
		Domain: TaskPlanDomainWork, PriorityLevel: strPtr("P3"),
		Meta: &PlanMeta{SourceType: "会议待办"},
	})
	if err != nil {
		t.Fatalf("创建工作计划失败: %v", err)
	}
	if work.Priority != 3 || work.WorkflowState == nil || *work.WorkflowState != string(WorkStateInbox) {
		t.Fatalf("P3/默认 inbox 不正确: %+v", work)
	}

	// 更新 meta 应合并而不是覆盖已有字段
	updated, err := UpdatePlan(ctx, work.ID, UpdatePlanRequest{
		Meta: &PlanMeta{NextAction: "提交代码"},
	})
	if err != nil {
		t.Fatalf("合并 meta 失败: %v", err)
	}
	meta := decodePlanMeta(updated.Meta)
	if meta.SourceType != "会议待办" || meta.NextAction != "提交代码" {
		t.Fatalf("meta 应合并保留旧字段: %+v", meta)
	}

	// 工作域不允许写入学习 meta；反之亦然
	if _, err := CreatePlan(ctx, CreatePlanRequest{
		Name: "bad", PlanType: TaskPlanTypeTodo, StartedAt: &started,
		Domain: TaskPlanDomainWork, Meta: &PlanMeta{Topic: "x"},
	}); err == nil {
		t.Fatalf("工作域不应接受学习 meta")
	}
	if _, err := CreatePlan(ctx, CreatePlanRequest{
		Name: "bad", PlanType: TaskPlanTypeTodo, StartedAt: &started,
		Domain: TaskPlanDomainLearning, Meta: &PlanMeta{SourceType: "正式需求"},
	}); err == nil {
		t.Fatalf("学习域不应接受工作 meta")
	}
	if _, err := CreatePlan(ctx, CreatePlanRequest{
		Name: "bad", PlanType: TaskPlanTypeTodo, StartedAt: &started,
		Domain: TaskPlanDomainLearning, PriorityLevel: strPtr("P1"),
	}); err == nil {
		t.Fatalf("P0–P3 仅应适用于工作分域")
	}
}
