package taskflow

import (
	"context"
	"testing"
	"time"

	"chaos-go/internal/framework/testutil"
	"gorm.io/gorm"
)

// 旧表用独立 DDL 建（不依赖旧模块模型），验证迁移工具在旧模块下线后仍可用。
func setupLegacyTables(t *testing.T, db *gorm.DB) {
	t.Helper()
	stmts := []string{
		`CREATE TABLE task_plans (
			id INTEGER PRIMARY KEY, parent_id INTEGER, name TEXT, status TEXT, plan_type TEXT,
			priority INTEGER DEFAULT 5, order_num INTEGER DEFAULT 0, link TEXT, raw_link TEXT, remark TEXT,
			content_size INTEGER, cron_expr TEXT, interval_days INTEGER, interval_hour INTEGER, interval_minute INTEGER,
			is_suspended INTEGER DEFAULT 0, domain TEXT DEFAULT 'general', workflow_state TEXT, priority_level TEXT,
			due_at DATETIME, mastery INTEGER, meta TEXT,
			fsrs_stability REAL DEFAULT 0, fsrs_difficulty REAL DEFAULT 0, fsrs_reps INTEGER DEFAULT 0,
			fsrs_lapses INTEGER DEFAULT 0, fsrs_state INTEGER DEFAULT 0, fsrs_last_review_at DATETIME,
			is_deleted INTEGER DEFAULT 0, created_at DATETIME, updated_at DATETIME
		)`,
		`CREATE TABLE tasks (
			id INTEGER PRIMARY KEY, plan_id INTEGER, status TEXT, scheduled_date DATETIME,
			started_at DATETIME, completed_at DATETIME, deadline DATETIME, rating INTEGER, remark TEXT,
			is_deleted INTEGER DEFAULT 0, created_at DATETIME, updated_at DATETIME
		)`,
	}
	for _, s := range stmts {
		if err := db.Exec(s).Error; err != nil {
			t.Fatalf("建旧表失败: %v", err)
		}
	}
}

func insertLegacyPlan(t *testing.T, db *gorm.DB, cols map[string]any) int {
	t.Helper()
	keys := ""
	placeholders := ""
	vals := []any{}
	for k, v := range cols {
		if keys != "" {
			keys += ", "
			placeholders += ", "
		}
		keys += k
		placeholders += "?"
		vals = append(vals, v)
	}
	if err := db.Exec("INSERT INTO task_plans ("+keys+") VALUES ("+placeholders+")", vals...).Error; err != nil {
		t.Fatalf("插入旧计划失败: %v", err)
	}
	var id int
	if err := db.Raw("SELECT last_insert_rowid()").Scan(&id).Error; err != nil {
		t.Fatal(err)
	}
	return id
}

func insertLegacyTask(t *testing.T, db *gorm.DB, cols map[string]any) {
	t.Helper()
	keys := ""
	placeholders := ""
	vals := []any{}
	for k, v := range cols {
		if keys != "" {
			keys += ", "
			placeholders += ", "
		}
		keys += k
		placeholders += "?"
		vals = append(vals, v)
	}
	if err := db.Exec("INSERT INTO tasks ("+keys+") VALUES ("+placeholders+")", vals...).Error; err != nil {
		t.Fatalf("插入旧任务失败: %v", err)
	}
}

func TestMigrateDryRunAndIdempotent(t *testing.T) {
	db := testutil.NewTestDB(t, tfModels()...)
	setupLegacyTables(t, db)
	ctx := context.Background()
	now := time.Now().Truncate(time.Second)

	// 根：工作容器（有子节点，自身无实例）→ 仅项目
	rootID := insertLegacyPlan(t, db, map[string]any{
		"name": "工作", "status": "started", "plan_type": "todo", "domain": "work",
		"created_at": now, "updated_at": now,
	})
	// 叶子：工作待办（带业务态与优先级）
	workID := insertLegacyPlan(t, db, map[string]any{
		"parent_id": rootID, "name": "登录需求", "status": "started", "plan_type": "todo",
		"domain": "work", "workflow_state": "developing", "priority_level": "P0",
		"created_at": now, "updated_at": now,
	})
	insertLegacyTask(t, db, map[string]any{
		"plan_id": workID, "status": "active", "started_at": now, "created_at": now, "updated_at": now,
	})
	// 叶子：学习记忆卡（FSRS 状态 + 历史）
	cardID := insertLegacyPlan(t, db, map[string]any{
		"name": "TCP", "status": "started", "plan_type": "interval", "domain": "learning",
		"workflow_state": "reviewing", "fsrs_reps": 3, "fsrs_stability": 5.5, "fsrs_difficulty": 4.2,
		"fsrs_state": 2, "fsrs_last_review_at": now, "mastery": 3,
		"created_at": now, "updated_at": now,
	})
	insertLegacyTask(t, db, map[string]any{
		"plan_id": cardID, "status": "done", "started_at": now.Add(-48 * time.Hour),
		"completed_at": now.Add(-47 * time.Hour), "rating": 3,
		"remark":     `{"answer":"三次握手","ai":{"coverage":80}}`,
		"created_at": now, "updated_at": now,
	})
	insertLegacyTask(t, db, map[string]any{
		"plan_id": cardID, "status": "active", "started_at": now, "created_at": now, "updated_at": now,
	})
	// 叶子：固定间隔重读
	readID := insertLegacyPlan(t, db, map[string]any{
		"name": "设计文档", "status": "started", "plan_type": "revisit", "interval_days": 14,
		"created_at": now, "updated_at": now,
	})
	// 挂起的叶子 → paused
	pausedID := insertLegacyPlan(t, db, map[string]any{
		"name": "暂停项", "status": "started", "plan_type": "todo", "is_suspended": 1,
		"created_at": now, "updated_at": now,
	})

	// dry-run：只统计不写
	report, err := MigrateFromTaskplan(ctx, MigrateRequest{DryRun: true})
	if err != nil {
		t.Fatalf("dry-run 失败: %v", err)
	}
	if report.ProjectsCreated != 1 || report.TasksCreated != 4 || report.OccurrencesCreated != 3 || report.CardsCreated != 1 {
		t.Fatalf("dry-run 统计错误: %+v", report)
	}
	tasks, _ := ListTasks(ctx, TaskFilter{})
	if len(tasks) != 0 {
		t.Fatal("dry-run 不应写库")
	}

	// 真跑
	report, err = MigrateFromTaskplan(ctx, MigrateRequest{})
	if err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	if report.ProjectsCreated != 1 || report.TasksCreated != 4 || report.OccurrencesCreated != 3 || report.CardsCreated != 1 {
		t.Fatalf("迁移统计错误: %+v", report)
	}
	if report.Suspended != 4 { // 4 个未挂起旧计划被置挂起（pausedID 已挂起不计）
		t.Fatalf("旧计划挂起数错误: %d", report.Suspended)
	}

	// 校验映射
	workTask, err := FindTaskByLegacyRef(ctx, "plan:"+itoa(workID))
	if err != nil || workTask == nil {
		t.Fatalf("工作任务未迁移: %v", err)
	}
	if workTask.Kind != "work" || workTask.WorkflowState != "developing" || workTask.Priority != PriorityP0 {
		t.Fatalf("工作字段映射错误: %+v", workTask)
	}
	if workTask.ProjectID == nil {
		t.Fatal("叶子应挂到祖先项目")
	}
	cardTask, _ := FindTaskByLegacyRef(ctx, "plan:"+itoa(cardID))
	if cardTask == nil || cardTask.Kind != "card" || cardTask.Mastery == nil || *cardTask.Mastery != 3 {
		t.Fatalf("记忆卡映射错误: %+v", cardTask)
	}
	card, _ := FindCardByTask(ctx, cardTask.ID)
	if card == nil || card.Reps != 3 || card.Stability != 5.5 {
		t.Fatalf("FSRS 状态未迁移: %+v", card)
	}
	occs, _ := ListOccurrencesByTask(ctx, cardTask.ID, 10)
	if len(occs) != 2 {
		t.Fatalf("实例数错误: %d", len(occs))
	}
	var doneOcc *Occurrence
	for i := range occs {
		if occs[i].Status == OccDone {
			doneOcc = &occs[i]
		}
	}
	if doneOcc == nil || doneOcc.Rating == nil || *doneOcc.Rating != 3 {
		t.Fatal("完成实例评分未迁移")
	}
	outcome := decodeMeta(doneOcc.Outcome)
	if outcome["answer"] != "三次握手" {
		t.Fatalf("remark JSON 应原样进 outcome: %+v", outcome)
	}
	readTask, _ := FindTaskByLegacyRef(ctx, "plan:"+itoa(readID))
	if readTask == nil || readTask.Kind != "reading" {
		t.Fatal("重读映射错误")
	}
	sched, _ := FindScheduleByTask(ctx, readTask.ID)
	if sched == nil || sched.Strategy != StrategyInterval || decodeParams(sched.Params)["days"] != float64(14) {
		t.Fatalf("间隔参数未迁移: %+v", sched)
	}
	pausedTask, _ := FindTaskByLegacyRef(ctx, "plan:"+itoa(pausedID))
	if pausedTask == nil || pausedTask.Status != TaskPaused {
		t.Fatal("挂起计划应迁移为 paused")
	}

	// 幂等重跑
	report2, err := MigrateFromTaskplan(ctx, MigrateRequest{})
	if err != nil {
		t.Fatalf("重跑失败: %v", err)
	}
	if report2.TasksCreated != 0 || report2.ProjectsCreated != 0 || report2.Skipped == 0 {
		t.Fatalf("重跑应全部跳过: %+v", report2)
	}
}

func TestMigrateBatchFilters(t *testing.T) {
	db := testutil.NewTestDB(t, tfModels()...)
	setupLegacyTables(t, db)
	ctx := context.Background()
	now := time.Now().Truncate(time.Second)

	rootID := insertLegacyPlan(t, db, map[string]any{
		"name": "学习根", "status": "started", "plan_type": "todo", "domain": "learning",
		"created_at": now, "updated_at": now,
	})
	insertLegacyPlan(t, db, map[string]any{
		"parent_id": rootID, "name": "子卡", "status": "started", "plan_type": "interval", "domain": "learning",
		"created_at": now, "updated_at": now,
	})
	insertLegacyPlan(t, db, map[string]any{
		"name": "工作项", "status": "started", "plan_type": "todo", "domain": "work",
		"created_at": now, "updated_at": now,
	})

	// 按分域
	report, err := MigrateFromTaskplan(ctx, MigrateRequest{Domain: "work"})
	if err != nil {
		t.Fatal(err)
	}
	if report.TasksCreated != 1 || report.ProjectsCreated != 0 {
		t.Fatalf("分域过滤错误: %+v", report)
	}
	// 按子树
	report, err = MigrateFromTaskplan(ctx, MigrateRequest{RootPlanID: rootID})
	if err != nil {
		t.Fatal(err)
	}
	if report.ProjectsCreated != 1 || report.TasksCreated != 1 {
		t.Fatalf("子树过滤错误: %+v", report)
	}
	// 剩余全量
	report, err = MigrateFromTaskplan(ctx, MigrateRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if report.TasksCreated != 0 && report.ProjectsCreated != 0 {
		// 已全部迁移，应无新增
		t.Fatalf("应无新增: %+v", report)
	}
}

func TestMigrateCreatedStaysCreated(t *testing.T) {
	db := testutil.NewTestDB(t, tfModels()...)
	setupLegacyTables(t, db)
	ctx := context.Background()
	now := time.Now().Truncate(time.Second)

	// 旧系统未开启的计划：迁移后应为 created，不生成实例
	createdID := insertLegacyPlan(t, db, map[string]any{
		"name": "未开启卡", "status": "created", "plan_type": "interval", "domain": "learning",
		"created_at": now, "updated_at": now,
	})
	startedID := insertLegacyPlan(t, db, map[string]any{
		"name": "已开启卡", "status": "started", "plan_type": "interval", "domain": "learning",
		"created_at": now, "updated_at": now,
	})
	insertLegacyTask(t, db, map[string]any{
		"plan_id": startedID, "status": "active", "started_at": now, "created_at": now, "updated_at": now,
	})

	report, err := MigrateFromTaskplan(ctx, MigrateRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if report.TasksCreated != 2 || report.OccurrencesCreated != 1 {
		t.Fatalf("未开启计划不应带入实例: %+v", report)
	}
	createdTask, _ := FindTaskByLegacyRef(ctx, "plan:"+itoa(createdID))
	if createdTask == nil || createdTask.Status != TaskCreated {
		t.Fatalf("未开启计划应迁移为 created: %+v", createdTask)
	}
	if n, _ := CountOccurrencesByTask(ctx, createdTask.ID); n != 0 {
		t.Fatal("created 任务不应有实例")
	}
	// 巡检也不给 created 排期
	Sweep(ctx)
	if n, _ := CountOccurrencesByTask(ctx, createdTask.ID); n != 0 {
		t.Fatal("巡检不应给 created 任务排期")
	}
	startedTask, _ := FindTaskByLegacyRef(ctx, "plan:"+itoa(startedID))
	if startedTask == nil || startedTask.Status != TaskActive {
		t.Fatal("已开启计划应迁移为 active")
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}