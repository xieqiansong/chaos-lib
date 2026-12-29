package taskflow

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// ---------- 创建 / 更新 / 查询 ----------

func resolveScheduleRequest(typ *TaskType, req *ScheduleRequest) (StrategyKind, map[string]any, int, MissPolicy, error) {
	kind := typ.DefaultStrategy
	params := map[string]any{}
	lookahead := 1
	miss := MissCatchUp
	if req != nil {
		if req.Strategy != "" {
			kind = StrategyKind(req.Strategy)
		}
		if req.Params != nil {
			params = req.Params
		}
		if req.Lookahead > 0 {
			lookahead = req.Lookahead
		}
		if req.MissPolicy != "" {
			miss = MissPolicy(req.MissPolicy)
		}
	}
	if lookahead > 10 {
		lookahead = 10
	}
	if miss != MissSkip && miss != MissCatchUp {
		return "", nil, 0, "", &InvalidStateError{Msg: "missPolicy 有效值: skip / catch_up"}
	}
	strat, err := GetStrategy(kind)
	if err != nil {
		return "", nil, 0, "", err
	}
	if err := strat.ValidateParams(params); err != nil {
		return "", nil, 0, "", err
	}
	return kind, params, lookahead, miss, nil
}

func CreateTask(ctx context.Context, req CreateTaskRequest) (*CreateTaskResult, error) {
	if strings.TrimSpace(req.Title) == "" {
		return nil, &InvalidStateError{Msg: "任务标题不能为空"}
	}
	kind := req.Kind
	if kind == "" {
		kind = "todo"
	}
	typ, err := GetType(kind)
	if err != nil {
		return nil, err
	}
	priority := Priority(req.Priority)
	if priority == "" {
		priority = PriorityP2
	}
	if !ValidPriority(priority) {
		return nil, &InvalidStateError{Msg: "优先级有效值: P0 / P1 / P2 / P3"}
	}

	workflowState := ""
	if typ.Workflow != nil {
		workflowState = req.WorkflowState
		if workflowState == "" {
			workflowState = typ.Workflow.Initial
		}
		if !typ.Workflow.ValidateState(workflowState) {
			return nil, &InvalidStateError{Msg: "无效的业务状态: " + workflowState}
		}
	}

	var parent *Task
	if req.ParentID != nil {
		parent, err = FindTask(ctx, *req.ParentID)
		if err != nil {
			return nil, err
		}
	}
	projectID := req.ProjectID
	if projectID == nil && parent != nil {
		projectID = parent.ProjectID
	}
	if projectID != nil {
		if _, err := FindProject(ctx, *projectID); err != nil {
			return nil, err
		}
	}

	strategy, params, lookahead, miss, err := resolveScheduleRequest(typ, req.Schedule)
	if err != nil {
		return nil, err
	}
	paramsRaw, err := encodeParams(params)
	if err != nil {
		return nil, err
	}
	metaRaw, err := encodeMeta(req.Meta)
	if err != nil {
		return nil, err
	}
	orderNum := 0
	if req.OrderNum != nil {
		orderNum = *req.OrderNum
	}

	initialStatus := TaskCreated
	if req.StartNow {
		initialStatus = TaskActive
	}
	task := Task{
		ProjectID:     projectID,
		ParentID:      req.ParentID,
		Kind:          kind,
		Title:         strings.TrimSpace(req.Title),
		Notes:         req.Notes,
		Status:        initialStatus,
		WorkflowState: workflowState,
		Priority:      priority,
		DueAt:         req.DueAt,
		Link:          req.Link,
		RawLink:       req.RawLink,
		Meta:          metaRaw,
		OrderNum:      orderNum,
	}
	if err := CreateTaskRow(ctx, &task); err != nil {
		return nil, fmt.Errorf("创建任务失败: %w", err)
	}
	sched := Schedule{
		TaskID:     task.ID,
		Strategy:   strategy,
		Params:     paramsRaw,
		Lookahead:  lookahead,
		MissPolicy: miss,
	}
	if err := CreateSchedule(ctx, &sched); err != nil {
		return nil, fmt.Errorf("创建排期失败: %w", err)
	}
	if strategy == StrategyFSRS {
		if err := SaveCard(ctx, &Card{TaskID: task.ID, State: int(fsrsNew)}); err != nil {
			return nil, fmt.Errorf("创建记忆卡失败: %w", err)
		}
	}

	now := time.Now()
	var first *Occurrence
	if req.StartNow {
		if strategy == StrategyManual && req.ScheduledAt != nil {
			first, err = createOccurrenceForTask(ctx, &task, &sched, req.ScheduledAt.Truncate(time.Second))
		} else {
			var strat ScheduleStrategy
			strat, err = GetStrategy(strategy)
			if err == nil {
				var at time.Time
				var ok bool
				at, ok, err = strat.Next(ctx, &task, &sched, now, nil)
				if err == nil && ok {
					first, err = createOccurrenceForTask(ctx, &task, &sched, at)
				}
			}
		}
		if err != nil {
			return nil, fmt.Errorf("生成首个实例失败: %w", err)
		}
	}

	_ = AddEvent(ctx, task.ID, nil, EventCreated, map[string]any{"kind": kind, "strategy": string(strategy), "startNow": req.StartNow}, "user")

	view := taskToView(&task)
	view.Schedule = scheduleToView(&sched)
	if strategy == StrategyFSRS {
		if card, _ := FindCardByTask(ctx, task.ID); card != nil {
			view.Card = cardToView(card)
		}
	}
	resp := &CreateTaskResult{Task: view}
	if first != nil {
		ov := occToView(first, now)
		resp.FirstOccurrence = &ov
	}
	return resp, nil
}

func UpdateTask(ctx context.Context, id int, req UpdateTaskRequest) (*TaskView, error) {
	task, err := FindTask(ctx, id)
	if err != nil {
		return nil, err
	}
	if task.Archived {
		return nil, &InvalidStateError{Msg: "已归档任务不可修改"}
	}
	now := time.Now()
	updates := map[string]any{}

	if req.Title != nil {
		if strings.TrimSpace(*req.Title) == "" {
			return nil, &InvalidStateError{Msg: "任务标题不能为空"}
		}
		updates["title"] = strings.TrimSpace(*req.Title)
	}
	if req.Notes != nil {
		updates["notes"] = *req.Notes
	}
	if req.Priority != nil {
		p := Priority(*req.Priority)
		if !ValidPriority(p) {
			return nil, &InvalidStateError{Msg: "优先级有效值: P0 / P1 / P2 / P3"}
		}
		updates["priority"] = p
	}
	if req.Link != nil {
		updates["link"] = *req.Link
	}
	if req.RawLink != nil {
		updates["raw_link"] = *req.RawLink
	}
	if req.ContentSize != nil {
		updates["content_size"] = *req.ContentSize
	}
	if req.OrderNum != nil {
		updates["order_num"] = *req.OrderNum
	}
	if req.ProjectID != nil {
		if _, err := FindProject(ctx, *req.ProjectID); err != nil {
			return nil, err
		}
		updates["project_id"] = *req.ProjectID
	}
	if req.ParentID != nil {
		if *req.ParentID == id {
			return nil, &InvalidStateError{Msg: "任务不能作为自己的子任务"}
		}
		if _, err := FindTask(ctx, *req.ParentID); err != nil {
			return nil, err
		}
		descendants, err := CollectDescendantTaskIDs(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, d := range descendants {
			if d == *req.ParentID {
				return nil, &InvalidStateError{Msg: "不能把任务挂到自己的子任务下"}
			}
		}
		updates["parent_id"] = *req.ParentID
	}
	if req.Meta != nil {
		merged := mergeMeta(task.Meta, req.Meta)
		raw, err := encodeMeta(merged)
		if err != nil {
			return nil, err
		}
		updates["meta"] = raw
	}
	if req.DueAt != nil {
		updates["due_at"] = *req.DueAt
	}

	if len(updates) > 0 {
		updates["updated_at"] = now
		if err := UpdateTaskColumns(ctx, id, updates); err != nil {
			return nil, fmt.Errorf("更新任务失败: %w", err)
		}
	}
	if req.DueAt != nil {
		if err := UpdatePendingDeadlinesForTask(ctx, id, req.DueAt.Truncate(time.Second), now); err != nil {
			return nil, fmt.Errorf("同步实例截止时间失败: %w", err)
		}
	}
	if req.Schedule != nil {
		sched, err := FindScheduleByTask(ctx, id)
		if err != nil {
			return nil, err
		}
		if sched == nil {
			return nil, ErrScheduleNotFound
		}
		typ, err := GetType(task.Kind)
		if err != nil {
			return nil, err
		}
		strategy, params, lookahead, miss, err := resolveScheduleRequest(typ, req.Schedule)
		if err != nil {
			return nil, err
		}
		paramsRaw, err := encodeParams(params)
		if err != nil {
			return nil, err
		}
		sched.Strategy = strategy
		sched.Params = paramsRaw
		sched.Lookahead = lookahead
		sched.MissPolicy = miss
		if err := SaveSchedule(ctx, sched); err != nil {
			return nil, fmt.Errorf("更新排期失败: %w", err)
		}
		if strategy == StrategyFSRS {
			if card, _ := FindCardByTask(ctx, id); card == nil {
				if err := SaveCard(ctx, &Card{TaskID: id, State: int(fsrsNew)}); err != nil {
					return nil, err
				}
			}
		}
	}

	_ = AddEvent(ctx, id, nil, EventUpdated, nil, "user")
	return GetTaskDetail(ctx, id)
}

func GetTaskDetail(ctx context.Context, id int) (*TaskView, error) {
	task, err := FindTask(ctx, id)
	if err != nil {
		return nil, err
	}
	view := taskToView(task)
	sched, err := FindScheduleByTask(ctx, id)
	if err != nil {
		return nil, err
	}
	view.Schedule = scheduleToView(sched)
	card, err := FindCardByTask(ctx, id)
	if err != nil {
		return nil, err
	}
	view.Card = cardToView(card)

	totals, err := TaskOccurrenceTotals(ctx, id)
	if err != nil {
		return nil, err
	}
	stats := &TaskStatsView{
		Total:     totals.Total,
		Completed: totals.Completed,
		Cancelled: totals.Cancelled,
		Skipped:   totals.Skipped,
		Pending:   totals.Pending,
	}
	dates, err := DoneDatesDesc(ctx, id, 400)
	if err != nil {
		return nil, err
	}
	stats.Streak = computeStreak(dates, time.Now())
	if len(dates) > 0 {
		stats.LastCompletedAt = &dates[0]
	}
	view.Stats = stats
	return &view, nil
}

func ListTaskViews(ctx context.Context, f TaskFilter) ([]TaskView, error) {
	tasks, err := ListTasks(ctx, f)
	if err != nil {
		return nil, err
	}
	ids := make([]int, 0, len(tasks))
	for _, t := range tasks {
		ids = append(ids, t.ID)
	}
	scheds, err := ListSchedulesByTasks(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]TaskView, 0, len(tasks))
	for i := range tasks {
		v := taskToView(&tasks[i])
		v.Schedule = scheduleToView(scheds[tasks[i].ID])
		out = append(out, v)
	}
	return out, nil
}

func DeleteTask(ctx context.Context, id int, cascade bool) error {
	if _, err := FindTask(ctx, id); err != nil {
		return err
	}
	if !cascade {
		children, err := CountChildTasks(ctx, id)
		if err != nil {
			return err
		}
		if children > 0 {
			return &InvalidStateError{Msg: "存在子任务，无法删除（可传 cascade=true 级联删除）"}
		}
	}
	ids := []int{id}
	if cascade {
		var err error
		ids, err = CollectDescendantTaskIDs(ctx, id)
		if err != nil {
			return err
		}
	}
	if err := SoftDeleteOccurrencesByTasks(ctx, ids); err != nil {
		return err
	}
	if err := SoftDeleteSchedulesByTasks(ctx, ids); err != nil {
		return err
	}
	if err := SoftDeleteCardsByTasks(ctx, ids); err != nil {
		return err
	}
	return SoftDeleteTasksByIDs(ctx, ids)
}

// ---------- 生命周期与业务流转 ----------

// completeTaskInternal 任务完成的唯一入口：状态 + 工作流终态投影 + 取消待做实例 + 事件。
func completeTaskInternal(ctx context.Context, task *Task, now time.Time) error {
	task.Status = TaskCompleted
	if typ, err := GetType(task.Kind); err == nil && typ.Workflow != nil {
		if !typ.Workflow.IsTerminal(task.WorkflowState) {
			if terminal := typ.Workflow.TerminalState(); terminal != "" {
				task.WorkflowState = terminal
			}
		}
	}
	task.UpdatedAt = now
	if err := SaveTask(ctx, task); err != nil {
		return err
	}
	if err := CancelPendingOccurrencesForTask(ctx, task.ID, now); err != nil {
		return err
	}
	return AddEvent(ctx, task.ID, nil, EventTaskCompleted, nil, "user")
}

func TransitionTask(ctx context.Context, id int, to string) (*TaskView, error) {
	task, err := FindTask(ctx, id)
	if err != nil {
		return nil, err
	}
	if task.Status != TaskActive && task.Status != TaskPaused && task.Status != TaskCreated {
		return nil, &InvalidStateError{Msg: "已结束的任务不可流转业务状态"}
	}
	typ, err := GetType(task.Kind)
	if err != nil {
		return nil, err
	}
	if typ.Workflow == nil {
		return nil, &InvalidStateError{Msg: "该类型没有业务工作流"}
	}
	from := task.WorkflowState
	if from == "" {
		from = typ.Workflow.Initial
	}
	if !typ.Workflow.CanTransition(from, to) {
		return nil, &InvalidStateError{Msg: fmt.Sprintf("不允许的业务流转: %s → %s", from, to)}
	}
	now := time.Now()
	task.WorkflowState = to
	task.UpdatedAt = now
	if err := SaveTask(ctx, task); err != nil {
		return nil, err
	}
	_ = AddEvent(ctx, id, nil, EventWorkflowChanged, map[string]any{"from": from, "to": to}, "user")
	if typ.Workflow.IsTerminal(to) {
		if err := completeTaskInternal(ctx, task, now); err != nil {
			return nil, err
		}
	}
	return GetTaskDetail(ctx, id)
}

func StartTask(ctx context.Context, id int) (*TaskView, error) {
	task, err := FindTask(ctx, id)
	if err != nil {
		return nil, err
	}
	if task.Status != TaskCreated {
		return nil, &InvalidStateError{Msg: "仅未开启任务可开启"}
	}
	now := time.Now()
	task.Status = TaskActive
	task.UpdatedAt = now
	if err := SaveTask(ctx, task); err != nil {
		return nil, err
	}
	sched, err := FindScheduleByTask(ctx, id)
	if err != nil {
		return nil, err
	}
	if sched != nil {
		strat, err := GetStrategy(sched.Strategy)
		if err != nil {
			return nil, err
		}
		at, ok, err := strat.Next(ctx, task, sched, now, nil)
		if err != nil {
			return nil, fmt.Errorf("生成首个实例失败: %w", err)
		}
		if ok {
			if _, err := createOccurrenceForTask(ctx, task, sched, at); err != nil {
				return nil, fmt.Errorf("生成首个实例失败: %w", err)
			}
		}
	}
	_ = AddEvent(ctx, id, nil, EventStarted, nil, "user")
	return GetTaskDetail(ctx, id)
}

func PauseTask(ctx context.Context, id int) (*TaskView, error) {
	task, err := FindTask(ctx, id)
	if err != nil {
		return nil, err
	}
	if task.Status != TaskActive {
		return nil, &InvalidStateError{Msg: "仅活跃任务可暂停"}
	}
	task.Status = TaskPaused
	task.UpdatedAt = time.Now()
	if err := SaveTask(ctx, task); err != nil {
		return nil, err
	}
	_ = AddEvent(ctx, id, nil, EventPaused, nil, "user")
	return GetTaskDetail(ctx, id)
}

func ResumeTask(ctx context.Context, id int) (*TaskView, error) {
	task, err := FindTask(ctx, id)
	if err != nil {
		return nil, err
	}
	if task.Status != TaskPaused {
		return nil, &InvalidStateError{Msg: "仅暂停任务可恢复"}
	}
	task.Status = TaskActive
	task.UpdatedAt = time.Now()
	if err := SaveTask(ctx, task); err != nil {
		return nil, err
	}
	_ = AddEvent(ctx, id, nil, EventResumed, nil, "user")
	return GetTaskDetail(ctx, id)
}

func CompleteTask(ctx context.Context, id int) (*TaskView, error) {
	task, err := FindTask(ctx, id)
	if err != nil {
		return nil, err
	}
	if task.Status != TaskActive && task.Status != TaskPaused && task.Status != TaskCreated {
		return nil, &InvalidStateError{Msg: "任务已结束"}
	}
	if err := completeTaskInternal(ctx, task, time.Now()); err != nil {
		return nil, err
	}
	return GetTaskDetail(ctx, id)
}

func CancelTask(ctx context.Context, id int) (*TaskView, error) {
	task, err := FindTask(ctx, id)
	if err != nil {
		return nil, err
	}
	if task.Status != TaskActive && task.Status != TaskPaused && task.Status != TaskCreated {
		return nil, &InvalidStateError{Msg: "任务已结束"}
	}
	now := time.Now()
	task.Status = TaskCancelled
	task.UpdatedAt = now
	if err := SaveTask(ctx, task); err != nil {
		return nil, err
	}
	if err := CancelPendingOccurrencesForTask(ctx, id, now); err != nil {
		return nil, err
	}
	_ = AddEvent(ctx, id, nil, EventTaskCancelled, nil, "user")
	return GetTaskDetail(ctx, id)
}

func ArchiveTask(ctx context.Context, id int, archived bool) (*TaskView, error) {
	task, err := FindTask(ctx, id)
	if err != nil {
		return nil, err
	}
	if task.Status != TaskCompleted && task.Status != TaskCancelled {
		return nil, &InvalidStateError{Msg: "仅已完成 / 已取消的任务可归档"}
	}
	task.Archived = archived
	task.UpdatedAt = time.Now()
	if err := SaveTask(ctx, task); err != nil {
		return nil, err
	}
	_ = AddEvent(ctx, id, nil, EventArchived, map[string]any{"archived": archived}, "user")
	return GetTaskDetail(ctx, id)
}

// ---------- 掌握度 / 原文 ----------

// UpdateMastery 人工确认后写入掌握度（0–5）与依据，禁止 Agent 自动调用。
func UpdateMastery(ctx context.Context, id int, req MasteryRequest) (*MasteryResponse, error) {
	if !req.Confirm {
		return nil, &InvalidStateError{Msg: "掌握度变更需人工确认（confirm=true）"}
	}
	if req.Mastery < 0 || req.Mastery > 5 {
		return nil, &InvalidStateError{Msg: "掌握度须为 0–5 的整数"}
	}
	analysisRef := strings.TrimSpace(req.AnalysisRef)
	reason := strings.TrimSpace(req.Reason)
	if analysisRef == "" && reason == "" {
		return nil, &InvalidStateError{Msg: "掌握度变更必须记录依据（analysisRef 或 reason）"}
	}
	task, err := FindTask(ctx, id)
	if err != nil {
		return nil, err
	}
	if task.Kind != "card" {
		return nil, &InvalidStateError{Msg: "仅记忆卡类型支持掌握度"}
	}
	if task.Status == TaskCompleted || task.Status == TaskCancelled {
		return nil, &InvalidStateError{Msg: "已结束的任务不可更新掌握度"}
	}

	now := time.Now()
	meta := decodeMeta(task.Meta)
	if analysisRef != "" {
		meta["analysisRef"] = analysisRef
	}
	if reason != "" {
		meta["masteryNote"] = reason
	}
	meta["confirmedAt"] = now.Format(time.RFC3339)
	raw, err := encodeMeta(meta)
	if err != nil {
		return nil, err
	}
	if err := UpdateTaskColumns(ctx, id, map[string]any{
		"mastery": req.Mastery, "meta": raw, "updated_at": now,
	}); err != nil {
		return nil, err
	}
	_ = AddEvent(ctx, id, nil, EventMasteryChanged, map[string]any{"mastery": req.Mastery}, "user")
	return &MasteryResponse{
		TaskID:      id,
		Mastery:     req.Mastery,
		AnalysisRef: analysisRef,
		Reason:      reason,
		ConfirmedAt: now,
	}, nil
}

var ErrNoRawLink = fmt.Errorf("taskflow: 该任务没有 rawLink，无法获取原文")

func FetchTaskRaw(ctx context.Context, id int) (*TaskRaw, error) {
	task, err := FindTask(ctx, id)
	if err != nil {
		return nil, err
	}
	if task.RawLink == "" {
		return nil, ErrNoRawLink
	}
	content, err := fetchRawContent(ctx, task.RawLink)
	if err != nil {
		return nil, fmt.Errorf("获取原文失败: %w", err)
	}
	return &TaskRaw{RawLink: task.RawLink, Content: content}, nil
}

// ---------- 派生统计 ----------

// computeStreak 连续完成天数：从今天（或昨天，允许当天还没做）向前数连续有完成记录的天数。
func computeStreak(dates []time.Time, now time.Time) int {
	if len(dates) == 0 {
		return 0
	}
	seen := map[string]bool{}
	for _, d := range dates {
		seen[d.Format("2006-01-02")] = true
	}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if !seen[day.Format("2006-01-02")] {
		day = day.AddDate(0, 0, -1)
	}
	streak := 0
	for seen[day.Format("2006-01-02")] {
		streak++
		day = day.AddDate(0, 0, -1)
	}
	return streak
}