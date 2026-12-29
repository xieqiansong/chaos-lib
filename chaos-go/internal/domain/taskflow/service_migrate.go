package taskflow

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"
)

// 旧 taskplan → taskflow 单向迁移工具。
// 刻意不 import 旧模块：用独立读模型直查旧表，旧模块下线后本工具仍可编译运行。
// 幂等键 legacy_ref（project:<id> / plan:<id>），可重跑；支持按分域 / 子树分批与 dry-run。
// 迁移成功后把旧计划置 is_suspended，停止旧巡检继续生成实例（避免双调度）。

type legacyPlan struct {
	ID               int
	ParentID         *int
	Name             string
	Status           string
	PlanType         string
	Priority         int
	OrderNum         int
	Link             *string
	RawLink          *string
	Remark           *string
	ContentSize      *int
	CronExpr         *string
	IntervalDays     *int
	IntervalHour     *int
	IntervalMinute   *int
	IsSuspended      bool
	Domain           string
	WorkflowState    *string
	PriorityLevel    *string
	DueAt            *time.Time
	Mastery          *int
	Meta             *string
	FsrsStability    float64
	FsrsDifficulty   float64
	FsrsReps         int
	FsrsLapses       int
	FsrsState        int
	FsrsLastReviewAt *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type legacyTask struct {
	ID          int
	PlanID      int
	Status      string
	StartedAt   *time.Time
	CompletedAt *time.Time
	Deadline    *time.Time
	Rating      *int
	Remark      *string
	CreatedAt   time.Time
}

func loadLegacyPlans(ctx context.Context) ([]legacyPlan, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []legacyPlan
	if err := g.Table("task_plans").Where("is_deleted = 0").Order("id ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取旧计划失败: %w", err)
	}
	return rows, nil
}

func loadLegacyTasks(ctx context.Context, planIDs []int) (map[int][]legacyTask, error) {
	out := map[int][]legacyTask{}
	if len(planIDs) == 0 {
		return out, nil
	}
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []legacyTask
	if err := g.Table("tasks").Where("is_deleted = 0 AND plan_id IN ?", planIDs).
		Order("id ASC").Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("读取旧任务失败: %w", err)
	}
	for _, r := range rows {
		out[r.PlanID] = append(out[r.PlanID], r)
	}
	return out, nil
}

// migrateKind 旧 plan_type + domain → 新 kind 组合。
func migrateKind(planType, domain string) string {
	switch planType {
	case "interval":
		return "card"
	case "revisit":
		return "reading"
	case "cron":
		if domain == "work" {
			return "report"
		}
		return "habit"
	default: // todo
		if domain == "work" {
			return "work"
		}
		return "todo"
	}
}

func migratePriority(level *string, numeric int) Priority {
	if level != nil && ValidPriority(Priority(*level)) {
		return Priority(*level)
	}
	switch {
	case numeric >= 9:
		return PriorityP0
	case numeric >= 7:
		return PriorityP1
	case numeric >= 5:
		return PriorityP2
	default:
		return PriorityP3
	}
}

func migrateTaskStatus(p legacyPlan) (TaskStatus, bool) {
	if p.IsSuspended {
		return TaskPaused, false
	}
	switch p.Status {
	case "created":
		return TaskCreated, false // 旧系统未开启的计划：不排期、不进待办
	case "completed":
		return TaskCompleted, false
	case "archived":
		return TaskCompleted, true
	default:
		return TaskActive, false
	}
}

func migrateScheduleParams(p legacyPlan, kind string) (StrategyKind, map[string]any) {
	switch kind {
	case "card":
		return StrategyFSRS, map[string]any{}
	case "reading":
		params := map[string]any{}
		if p.IntervalDays != nil {
			params["days"] = *p.IntervalDays
		}
		if p.IntervalHour != nil {
			params["hours"] = *p.IntervalHour
		}
		if p.IntervalMinute != nil {
			params["minutes"] = *p.IntervalMinute
		}
		return StrategyInterval, params
	case "habit", "report":
		expr := ""
		if p.CronExpr != nil {
			expr = *p.CronExpr
		}
		return StrategyCron, map[string]any{"cronExpr": expr}
	default:
		return StrategyManual, map[string]any{}
	}
}

// legacyOutcome 旧 remark → 结构化 outcome：JSON 对象原样保留，纯文本包成 note。
func legacyOutcome(remark *string) map[string]any {
	if remark == nil || *remark == "" {
		return nil
	}
	var obj map[string]any
	if json.Unmarshal([]byte(*remark), &obj) == nil && obj != nil {
		return obj
	}
	return map[string]any{"note": *remark}
}

func legacyDepth(p legacyPlan, byID map[int]legacyPlan) int {
	depth := 0
	cur := p
	for cur.ParentID != nil {
		parent, ok := byID[*cur.ParentID]
		if !ok {
			break
		}
		depth++
		cur = parent
	}
	return depth
}

// MigrateFromTaskplan 执行迁移。DryRun 只统计不写库。
func MigrateFromTaskplan(ctx context.Context, req MigrateRequest) (*MigrateReport, error) {
	plans, err := loadLegacyPlans(ctx)
	if err != nil {
		return nil, err
	}
	byID := map[int]legacyPlan{}
	childCount := map[int]int{}
	for _, p := range plans {
		byID[p.ID] = p
		if p.ParentID != nil {
			childCount[*p.ParentID]++
		}
	}

	// 分批过滤：分域 + 子树
	targets := make([]legacyPlan, 0, len(plans))
	for _, p := range plans {
		if req.Domain != "" && p.Domain != req.Domain {
			continue
		}
		if req.RootPlanID > 0 {
			cur := p
			inSubtree := false
			for {
				if cur.ID == req.RootPlanID {
					inSubtree = true
					break
				}
				if cur.ParentID == nil {
					break
				}
				parent, ok := byID[*cur.ParentID]
				if !ok {
					break
				}
				cur = parent
			}
			if !inSubtree {
				continue
			}
		}
		targets = append(targets, p)
	}
	// 父先子后
	sort.SliceStable(targets, func(i, j int) bool {
		return legacyDepth(targets[i], byID) < legacyDepth(targets[j], byID)
	})

	targetIDs := make([]int, 0, len(targets))
	for _, p := range targets {
		targetIDs = append(targetIDs, p.ID)
	}
	legacyTasks, err := loadLegacyTasks(ctx, targetIDs)
	if err != nil {
		return nil, err
	}

	report := &MigrateReport{DryRun: req.DryRun}
	planProject := map[int]int{} // 旧计划 ID → 新项目 ID（含合成任务的容器）
	migratedPlanIDs := []int{}

	for _, p := range targets {
		hasChildren := childCount[p.ID] > 0
		var projectID *int
		if p.ParentID != nil {
			if pid, ok := planProject[*p.ParentID]; ok {
				projectID = &pid
			}
		}

		if hasChildren {
			// 容器节点 → 项目
			ref := fmt.Sprintf("project:%d", p.ID)
			existing, err := FindProjectByLegacyRef(ctx, ref)
			if err != nil {
				return nil, err
			}
			if existing != nil {
				planProject[p.ID] = existing.ID
				report.Skipped++
			} else {
				proj := Project{ParentID: projectID, Name: p.Name, OrderNum: p.OrderNum, LegacyRef: ref}
				if p.Remark != nil {
					proj.Remark = *p.Remark
				}
				if !req.DryRun {
					if err := CreateProjectRow(ctx, &proj); err != nil {
						return nil, fmt.Errorf("迁移项目失败(plan %d): %w", p.ID, err)
					}
					report.ProjectsCreated++
					report.Details = append(report.Details, fmt.Sprintf("plan#%d 「%s」 → project#%d", p.ID, p.Name, proj.ID))
				} else {
					report.ProjectsCreated++
				}
				planProject[p.ID] = proj.ID
			}
			// 容器自身若有执行语义（有实例历史或非 todo），在其下合成一个任务承载
			migratedPlanIDs = append(migratedPlanIDs, p.ID)
			if len(legacyTasks[p.ID]) == 0 && p.PlanType == "todo" {
				continue
			}
			pid := planProject[p.ID]
			projectID = &pid
		}

		// 叶子（或容器的合成任务）→ 任务
		ref := fmt.Sprintf("plan:%d", p.ID)
		existingTask, err := FindTaskByLegacyRef(ctx, ref)
		if err != nil {
			return nil, err
		}
		if existingTask != nil {
			report.Skipped++
			migratedPlanIDs = append(migratedPlanIDs, p.ID)
			continue
		}

		kind := migrateKind(p.PlanType, p.Domain)
		typ, err := GetType(kind)
		if err != nil {
			return nil, err
		}
		status, archived := migrateTaskStatus(p)
		workflowState := ""
		if typ.Workflow != nil {
			workflowState = typ.Workflow.Initial
			if p.WorkflowState != nil && typ.Workflow.ValidateState(*p.WorkflowState) {
				workflowState = *p.WorkflowState
			}
			// 旧终态计划保持终态
			if status == TaskCompleted && !typ.Workflow.IsTerminal(workflowState) {
				workflowState = typ.Workflow.TerminalState()
			}
		}
		task := Task{
			ProjectID:     projectID,
			Kind:          kind,
			Title:         p.Name,
			Status:        status,
			WorkflowState: workflowState,
			Priority:      migratePriority(p.PriorityLevel, p.Priority),
			DueAt:         p.DueAt,
			Mastery:       p.Mastery,
			OrderNum:      p.OrderNum,
			Archived:      archived,
			LegacyRef:     ref,
			CreatedAt:     p.CreatedAt,
		}
		if p.Link != nil {
			task.Link = *p.Link
		}
		if p.RawLink != nil {
			task.RawLink = *p.RawLink
		}
		if p.Remark != nil {
			task.Notes = *p.Remark
		}
		if p.ContentSize != nil {
			task.ContentSize = *p.ContentSize
		}
		if p.Meta != nil {
			task.Meta = *p.Meta
		}

		strategy, params := migrateScheduleParams(p, kind)
		paramsRaw, _ := encodeParams(params)

		if !req.DryRun {
			if err := CreateTaskRow(ctx, &task); err != nil {
				return nil, fmt.Errorf("迁移任务失败(plan %d): %w", p.ID, err)
			}
			sched := Schedule{TaskID: task.ID, Strategy: strategy, Params: paramsRaw, Lookahead: 1, MissPolicy: MissCatchUp}
			if err := CreateSchedule(ctx, &sched); err != nil {
				return nil, fmt.Errorf("迁移排期失败(plan %d): %w", p.ID, err)
			}
			if strategy == StrategyFSRS {
				card := Card{
					TaskID:       task.ID,
					Stability:    p.FsrsStability,
					Difficulty:   p.FsrsDifficulty,
					Reps:         p.FsrsReps,
					Lapses:       p.FsrsLapses,
					State:        p.FsrsState,
					LastReviewAt: p.FsrsLastReviewAt,
				}
				if err := SaveCard(ctx, &card); err != nil {
					return nil, fmt.Errorf("迁移记忆卡失败(plan %d): %w", p.ID, err)
				}
				report.CardsCreated++
			}
			report.TasksCreated++
			report.Details = append(report.Details, fmt.Sprintf("plan#%d 「%s」 → task#%d (%s)", p.ID, p.Name, task.ID, kind))
			_ = AddEvent(ctx, task.ID, nil, EventMigrated, map[string]any{"legacyPlanId": p.ID}, "migrate")
		} else {
			report.TasksCreated++
			if strategy == StrategyFSRS {
				report.CardsCreated++
			}
		}

		// 实例迁移
		for _, lt := range legacyTasks[p.ID] {
			scheduledAt := lt.CreatedAt
			if lt.StartedAt != nil {
				scheduledAt = *lt.StartedAt
			}
			occStatus := OccScheduled
			switch lt.Status {
			case "done":
				occStatus = OccDone
			case "cancelled":
				occStatus = OccCancelled
			}
			occ := Occurrence{
				TaskID:      task.ID,
				ScheduledAt: scheduledAt.Truncate(time.Second),
				StartedAt:   lt.StartedAt,
				CompletedAt: lt.CompletedAt,
				Deadline:    lt.Deadline,
				Status:      occStatus,
				Rating:      lt.Rating,
			}
			if outcome := legacyOutcome(lt.Remark); outcome != nil {
				if raw, err := encodeMeta(outcome); err == nil {
					occ.Outcome = raw
				}
			}
			if !req.DryRun {
				if err := CreateOccurrence(ctx, &occ); err != nil {
					return nil, fmt.Errorf("迁移实例失败(task %d): %w", lt.ID, err)
				}
			}
			report.OccurrencesCreated++
		}
		migratedPlanIDs = append(migratedPlanIDs, p.ID)
	}

	// 停止旧调度：已迁移的旧计划置挂起（dry-run 不写）
	if !req.DryRun && len(migratedPlanIDs) > 0 {
		g, err := db(ctx)
		if err != nil {
			return nil, err
		}
		res := g.Table("task_plans").
			Where("id IN ? AND is_suspended = ? AND is_deleted = 0", migratedPlanIDs, false).
			Update("is_suspended", true)
		if res.Error != nil {
			return nil, fmt.Errorf("挂起旧计划失败: %w", res.Error)
		}
		report.Suspended = int(res.RowsAffected)
	}

	if len(report.Details) > 200 {
		report.Details = report.Details[:200]
	}
	return report, nil
}