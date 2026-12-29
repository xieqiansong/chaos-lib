package taskplan

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
)

func buildTaskPlanTree(plans []TaskPlan) []TaskPlanTree {
	childrenMap := make(map[int][]TaskPlan)
	var roots []TaskPlan

	for _, p := range plans {
		if p.ParentID == nil {
			roots = append(roots, p)
		} else {
			childrenMap[*p.ParentID] = append(childrenMap[*p.ParentID], p)
		}
	}

	sortByOrder := func(list []TaskPlan) {
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].OrderNum != list[j].OrderNum {
				return list[i].OrderNum < list[j].OrderNum
			}
			return list[i].ID < list[j].ID
		})
	}

	sortByOrder(roots)
	for _, children := range childrenMap {
		sortByOrder(children)
	}

	var build func(parent TaskPlan) TaskPlanTree
	build = func(parent TaskPlan) TaskPlanTree {
		node := TaskPlanTree{TaskPlan: parent}
		node.HasLink = parent.Link != nil
		node.Link = nil
		for _, child := range childrenMap[parent.ID] {
			node.Children = append(node.Children, build(child))
		}
		return node
	}

	result := make([]TaskPlanTree, 0, len(roots))
	for _, root := range roots {
		result = append(result, build(root))
	}
	return result
}

func filterPlansWithAncestors(plans []TaskPlan, keyword string) []TaskPlan {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return plans
	}
	lower := strings.ToLower(keyword)
	byID := make(map[int]TaskPlan, len(plans))
	for _, p := range plans {
		byID[p.ID] = p
	}

	keep := make(map[int]bool)
	markWithAncestors := func(start TaskPlan) {
		cur := start
		for {
			if keep[cur.ID] {
				break
			}
			keep[cur.ID] = true
			if cur.ParentID == nil {
				break
			}
			parent, ok := byID[*cur.ParentID]
			if !ok {
				break
			}
			cur = parent
		}
	}
	for _, p := range plans {
		name := strings.ToLower(p.Name)
		remark := ""
		if p.Remark != nil {
			remark = strings.ToLower(*p.Remark)
		}
		if strings.Contains(name, lower) || strings.Contains(remark, lower) {
			markWithAncestors(p)
		}
	}

	filtered := make([]TaskPlan, 0, len(keep))
	for _, p := range plans {
		if keep[p.ID] {
			filtered = append(filtered, p)
		}
	}
	return filtered
}

func CreatePlan(ctx context.Context, req CreatePlanRequest) (*PlanResponse, error) {
	planType := req.PlanType
	if planType == "" {
		planType = TaskPlanTypeTodo
	}
	if planType == TaskPlanTypeTodo && req.StartedAt == nil {
		return nil, &InvalidStateError{Msg: "待办类型必须传 startedAt"}
	}
	if err := validateIntervalFields(req.IntervalDays, req.IntervalHour, req.IntervalMinute); err != nil {
		return nil, err
	}
	orderNum := 0
	if req.OrderNum != nil {
		orderNum = *req.OrderNum
	}
	domain := req.Domain
	if domain == "" && req.ParentID != nil {
		if parent, err := FindActiveTaskPlan(ctx, *req.ParentID); err == nil {
			domain = parent.Domain
		}
	}
	domain, err := normalizeDomain(domain)
	if err != nil {
		return nil, err
	}
	state := req.WorkflowState
	if state == nil || strings.TrimSpace(*state) == "" {
		state = defaultWorkflowState(domain)
	}
	priority, err := validateDomainFields(domain, state, req.PriorityLevel, req.Priority, req.Meta)
	if err != nil {
		return nil, err
	}
	metaRaw, err := encodePlanMeta(req.Meta)
	if err != nil {
		return nil, err
	}

	plan := TaskPlan{
		ParentID:       req.ParentID,
		Name:           req.Name,
		Status:         TaskPlanStatusCreated,
		PlanType:       planType,
		CronExpr:       req.CronExpr,
		OrderNum:       orderNum,
		Priority:       priority,
		Remark:         req.Remark,
		Link:           req.Link,
		IntervalDays:   req.IntervalDays,
		IntervalHour:   req.IntervalHour,
		IntervalMinute: req.IntervalMinute,
		Domain:         domain,
		WorkflowState:  state,
		PriorityLevel:  req.PriorityLevel,
		DueAt:          req.DueAt,
		Meta:           metaRaw,
	}
	syncStatusWithWorkflowState(&plan, state, time.Now())
	if err := CreateTaskPlanRow(ctx, &plan); err != nil {
		return nil, fmt.Errorf("创建任务计划失败: %w", err)
	}

	resp := &PlanResponse{
		ID:            plan.ID,
		ParentID:      plan.ParentID,
		Name:          plan.Name,
		Status:        plan.Status,
		PlanType:      plan.PlanType,
		Domain:        plan.Domain,
		WorkflowState: plan.WorkflowState,
		PriorityLevel: plan.PriorityLevel,
		DueAt:         plan.DueAt,
		Mastery:       plan.Mastery,
		CronExpr:      plan.CronExpr,
		OrderNum:      plan.OrderNum,
		Priority:      plan.Priority,
		Remark:        plan.Remark,
		Link:          plan.Link,
		CreatedAt:     plan.CreatedAt,
		UpdatedAt:     plan.UpdatedAt,
	}
	if plan.Meta != nil {
		meta := decodePlanMeta(plan.Meta)
		resp.Meta = &meta
	}
	if plan.PlanType == TaskPlanTypeTodo {
		firstTask, err := generateTask(ctx, &plan, *req.StartedAt, nil)
		if err != nil {
			return nil, fmt.Errorf("生成任务失败: %w", err)
		}
		if req.DueAt != nil {
			firstTask.Deadline = req.DueAt
			if err := SaveTask(ctx, firstTask); err != nil {
				return nil, fmt.Errorf("保存任务截止时间失败: %w", err)
			}
		}
		resp.FirstTask = taskToView(*firstTask)
	}
	return resp, nil
}

func UpdatePlan(ctx context.Context, id int, req UpdatePlanRequest) (*TaskPlan, error) {
	plan, err := FindActiveTaskPlan(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := validateIntervalFields(req.IntervalDays, req.IntervalHour, req.IntervalMinute); err != nil {
		return nil, err
	}
	now := time.Now()
	updated := map[string]interface{}{}

	effectiveDomain := plan.Domain
	if req.Domain != "" {
		d, err := normalizeDomain(req.Domain)
		if err != nil {
			return nil, err
		}
		effectiveDomain = d
	}
	domainChanged := effectiveDomain != plan.Domain
	if domainChanged {
		if plan.Mastery != nil && effectiveDomain != TaskPlanDomainLearning {
			return nil, &InvalidStateError{Msg: "计划已有掌握度记录，不可切换出学习分域"}
		}
		if plan.Status == TaskPlanStatusCompleted || plan.Status == TaskPlanStatusArchived {
			return nil, &InvalidStateError{Msg: "已完成/已归档的计划不可切换分域"}
		}
		updated["domain"] = effectiveDomain
	}

	effectiveState := plan.WorkflowState
	if domainChanged && req.WorkflowState == nil {
		effectiveState = defaultWorkflowState(effectiveDomain)
	}
	if req.WorkflowState != nil {
		s := strings.TrimSpace(*req.WorkflowState)
		if s == "" {
			effectiveState = nil
		} else {
			effectiveState = &s
		}
	}
	stateProvided := req.WorkflowState != nil || domainChanged
	if stateProvided && (plan.Status == TaskPlanStatusCompleted || plan.Status == TaskPlanStatusArchived) &&
		!isTerminalWorkflowState(effectiveDomain, effectiveState) {
		return nil, &InvalidStateError{Msg: "已完成/已归档的计划不可回退工作流状态"}
	}

	effectiveLevel := plan.PriorityLevel
	if domainChanged && effectiveDomain != TaskPlanDomainWork {
		effectiveLevel = nil
	}
	if req.PriorityLevel != nil {
		l := strings.TrimSpace(*req.PriorityLevel)
		if l == "" {
			effectiveLevel = nil
		} else {
			effectiveLevel = &l
		}
	}

	effectivePriority := plan.Priority
	if req.Priority != nil {
		effectivePriority = *req.Priority
	}

	baseMeta := decodePlanMeta(plan.Meta)
	if domainChanged {
		baseMeta = PlanMeta{}
	}
	mergedMeta := baseMeta
	if req.Meta != nil {
		mergedMeta = mergePlanMeta(baseMeta, *req.Meta)
	}
	metaProvided := req.Meta != nil || domainChanged
	var metaForValidation *PlanMeta
	if metaProvided {
		metaForValidation = &mergedMeta
	} else if plan.Meta != nil {
		m := baseMeta
		metaForValidation = &m
	}
	score, err := validateDomainFields(effectiveDomain, effectiveState, effectiveLevel, &effectivePriority, metaForValidation)
	if err != nil {
		return nil, err
	}

	if req.Name != nil {
		updated["name"] = *req.Name
	}
	if req.ParentID != nil {
		updated["parent_id"] = *req.ParentID
	} else {
		updated["parent_id"] = nil
	}
	if req.PlanType != "" {
		updated["plan_type"] = req.PlanType
	}
	if req.OrderNum != nil {
		updated["order_num"] = *req.OrderNum
	}
	if req.Priority != nil {
		updated["priority"] = *req.Priority
	}
	if req.PriorityLevel != nil || domainChanged {
		if effectiveLevel == nil {
			updated["priority_level"] = nil
		} else {
			updated["priority_level"] = *effectiveLevel
		}
	}
	if req.PriorityLevel != nil && effectiveLevel != nil {
		updated["priority"] = score
	}
	if metaProvided {
		metaRaw, err := encodePlanMeta(&mergedMeta)
		if err != nil {
			return nil, err
		}
		if metaRaw == nil {
			updated["meta"] = nil
		} else {
			updated["meta"] = *metaRaw
		}
	}
	if req.DueAt != nil {
		updated["due_at"] = *req.DueAt
	}
	if stateProvided {
		if effectiveState == nil {
			updated["workflow_state"] = nil
		} else {
			updated["workflow_state"] = *effectiveState
		}
	}
	if req.Remark != nil {
		updated["remark"] = *req.Remark
	}
	if req.Link != nil {
		updated["link"] = *req.Link
	}
	if req.CronExpr != nil {
		updated["cron_expr"] = *req.CronExpr
	}
	if req.IntervalDays != nil {
		updated["interval_days"] = *req.IntervalDays
	}
	if req.IntervalHour != nil {
		updated["interval_hour"] = *req.IntervalHour
	}
	if req.IntervalMinute != nil {
		updated["interval_minute"] = *req.IntervalMinute
	}
	oldStatus := plan.Status
	if stateProvided && effectiveState != nil {
		syncStatusWithWorkflowState(plan, effectiveState, now)
	}
	if plan.Status != oldStatus {
		updated["status"] = plan.Status
	}
	if len(updated) == 0 {
		return GetTaskPlanByID(ctx, id)
	}
	updated["updated_at"] = now
	if err := UpdateTaskPlanColumns(ctx, id, updated); err != nil {
		return nil, fmt.Errorf("更新失败: %w", err)
	}
	if stateProvided && isTerminalWorkflowState(effectiveDomain, effectiveState) && oldStatus != TaskPlanStatusCompleted {
		if err := CompleteActiveTasksForPlan(ctx, id, now); err != nil {
			return nil, fmt.Errorf("完成任务失败: %w", err)
		}
	}
	if req.DueAt != nil {
		if err := UpdateActiveTasksDeadlineForPlan(ctx, id, *req.DueAt, now); err != nil {
			return nil, fmt.Errorf("更新任务截止时间失败: %w", err)
		}
	}
	plan, err = GetTaskPlanByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("读取失败: %w", err)
	}
	return plan, nil
}

// validateIntervalFields 校验间隔分量非负；全缺省/全 0 时调度层回退到默认间隔。
func validateIntervalFields(days, hours, minutes *int) error {
	for _, v := range []*int{days, hours, minutes} {
		if v != nil && *v < 0 {
			return &InvalidStateError{Msg: "间隔天数/小时/分钟不能为负数"}
		}
	}
	return nil
}

func StartPlan(ctx context.Context, id int) (*PlanStateResponse, error) {
	plan, err := FindActiveTaskPlan(ctx, id)
	if err != nil {
		return nil, err
	}
	if plan.Status != TaskPlanStatusCreated && plan.Status != TaskPlanStatusStarted {
		return nil, &InvalidStateError{Msg: "当前状态不允许开启"}
	}
	if plan.IsSuspended {
		return nil, &InvalidStateError{Msg: "计划已挂起，请先恢复再开启"}
	}

	plan.Status = TaskPlanStatusStarted
	plan.UpdatedAt = time.Now()
	if err := SaveTaskPlan(ctx, plan); err != nil {
		return nil, fmt.Errorf("更新失败: %w", err)
	}

	activeCount, err := CountActiveTasks(ctx, plan.ID)
	if err != nil {
		return nil, fmt.Errorf("检查任务失败: %w", err)
	}
	resp := &PlanStateResponse{
		ID:            plan.ID,
		Name:          plan.Name,
		Status:        plan.Status,
		PlanType:      plan.PlanType,
		Domain:        plan.Domain,
		WorkflowState: plan.WorkflowState,
		UpdatedAt:     plan.UpdatedAt,
	}
	if activeCount == 0 {
		respTask, err := generateTask(ctx, plan, time.Now(), nil)
		if err != nil {
			return nil, fmt.Errorf("生成任务失败: %w", err)
		}
		resp.FirstTask = taskToView(*respTask)
	}
	return resp, nil
}

func CompletePlan(ctx context.Context, id int) (*TaskPlan, error) {
	plan, err := FindActiveTaskPlan(ctx, id)
	if err != nil {
		return nil, err
	}
	if plan.Status != TaskPlanStatusStarted {
		return nil, &InvalidStateError{Msg: "当前状态不允许完成"}
	}
	now := time.Now()
	plan.Status = TaskPlanStatusCompleted
	plan.UpdatedAt = now
	if plan.Domain == TaskPlanDomainWork {
		state := string(WorkStateDone)
		plan.WorkflowState = &state
	} else if plan.Domain == TaskPlanDomainLearning {
		state := string(LearningStateMastered)
		plan.WorkflowState = &state
	}
	if err := CompleteActiveTasksForPlan(ctx, id, now); err != nil {
		return nil, fmt.Errorf("更新任务失败: %w", err)
	}
	if plan.WorkflowState != nil {
		if err := UpdateTaskPlanColumns(ctx, id, map[string]interface{}{
			"workflow_state": *plan.WorkflowState,
			"updated_at":     now,
		}); err != nil {
			return nil, fmt.Errorf("更新工作流状态失败: %w", err)
		}
	}
	return plan, nil
}

func ArchivePlan(ctx context.Context, id int) (*TaskPlan, error) {
	plan, err := FindActiveTaskPlan(ctx, id)
	if err != nil {
		return nil, err
	}
	if plan.Status != TaskPlanStatusCompleted {
		return nil, &InvalidStateError{Msg: "当前状态不允许归档"}
	}
	plan.Status = TaskPlanStatusArchived
	plan.UpdatedAt = time.Now()
	if err := SaveTaskPlan(ctx, plan); err != nil {
		return nil, fmt.Errorf("更新失败: %w", err)
	}
	return plan, nil
}

func DeletePlan(ctx context.Context, id int, cascade bool) (*DeletePlanResponse, error) {
	if _, err := FindActiveTaskPlan(ctx, id); err != nil {
		return nil, err
	}
	if !cascade {
		childCount, err := CountChildPlans(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("检查子任务失败: %w", err)
		}
		activeTaskCount, err := CountActiveTasks(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("检查任务失败: %w", err)
		}
		if childCount > 0 {
			return nil, &InvalidStateError{Msg: "存在子任务计划，无法删除"}
		}
		if activeTaskCount > 0 {
			return nil, &InvalidStateError{Msg: "存在未完成的任务，无法删除"}
		}
	}
	deletedPlanCount, err := SoftDeletePlanAndTasks(ctx, id, cascade)
	if err != nil {
		return nil, fmt.Errorf("删除任务计划失败: %w", err)
	}
	resp := &DeletePlanResponse{Message: "删除成功", Cascade: cascade}
	if cascade {
		resp.DeletedPlanCount = &deletedPlanCount
	}
	return resp, nil
}

func SuspendPlans(ctx context.Context, id int) error {
	return updateDescendants(ctx, id, map[string]interface{}{"is_suspended": true}, "挂起失败")
}

func ResumePlans(ctx context.Context, id int) error {
	return updateDescendants(ctx, id, map[string]interface{}{"is_suspended": false}, "恢复失败")
}

func SetPlanPriority(ctx context.Context, id int, priority int) error {
	return updateDescendants(ctx, id, map[string]interface{}{"priority": priority}, "更新优先级失败")
}

// BatchUpdatePlans 递归批量设置计划类型与优先级（含自身及全部后代）。
// 两个字段可任选其一或同时设置；至少需要一个字段，否则视为无效。
func BatchUpdatePlans(ctx context.Context, id int, planType *TaskPlanType, priority *int) error {
	if _, err := FindActiveTaskPlan(ctx, id); err != nil {
		return err
	}
	updates := map[string]interface{}{}
	if planType != nil {
		switch *planType {
		case TaskPlanTypeTodo, TaskPlanTypeCron, TaskPlanTypeInterval, TaskPlanTypeRevisit:
			updates["plan_type"] = *planType
		default:
			return &InvalidStateError{Msg: "无效的任务类型"}
		}
	}
	if priority != nil {
		if *priority < 0 {
			return &InvalidStateError{Msg: "优先级不能为负数"}
		}
		updates["priority"] = *priority
	}
	if len(updates) == 0 {
		return &InvalidStateError{Msg: "请至少选择类型或优先级中的一项"}
	}
	return updateDescendants(ctx, id, updates, "批量设置失败")
}

func updateDescendants(ctx context.Context, id int, columns map[string]interface{}, errMsg string) error {
	if _, err := FindActiveTaskPlan(ctx, id); err != nil {
		return err
	}
	ids, err := CollectDescendantPlanIDs(ctx, id)
	if err != nil {
		return fmt.Errorf("收集子任务失败: %w", err)
	}
	columns = cloneColumns(columns)
	columns["updated_at"] = time.Now()
	if err := UpdatePlanColumnsByIDs(ctx, ids, columns); err != nil {
		return fmt.Errorf("%s: %w", errMsg, err)
	}
	return nil
}

func cloneColumns(src map[string]interface{}) map[string]interface{} {
	dst := make(map[string]interface{}, len(src)+1)
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func PlanTree(ctx context.Context, keyword string) ([]TaskPlanTree, error) {
	plans, err := ListPlanTreeRows(ctx)
	if err != nil {
		return nil, err
	}
	return buildTaskPlanTree(filterPlansWithAncestors(plans, keyword)), nil
}

func PlanTasks(ctx context.Context, id int) ([]Task, error) {
	if _, err := FindActiveTaskPlan(ctx, id); err != nil {
		return nil, err
	}
	return ListTasksByPlan(ctx, id)
}

func FetchPlanRaw(ctx context.Context, id int) (*PlanRaw, error) {
	plan, err := FindActiveTaskPlan(ctx, id)
	if err != nil {
		return nil, err
	}
	if plan.RawLink == nil || *plan.RawLink == "" {
		return nil, ErrNoRawLink
	}
	content, err := fetchRawContent(ctx, *plan.RawLink)
	if err != nil {
		return nil, fmt.Errorf("获取原文失败: %w", err)
	}
	return &PlanRaw{RawLink: *plan.RawLink, Content: content}, nil
}
