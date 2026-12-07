package taskplan

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"sort"
	"strings"
	"time"

	"chaos-go/internal/platform/deepseek"

	"github.com/robfig/cron/v3"
)

const (
	schedulerInterval = time.Minute
	cronLookahead     = 1
	cronSweepCap      = 50

	defaultRootPlanName = "每日任务"

	maxOriginalLen = 4096
	maxAnswerLen   = 1024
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

func generateTask(plan *TaskPlan, now time.Time, rating *FsrsRating) (*Task, error) {
	now = now.Truncate(time.Second)
	task := Task{
		PlanID:    plan.ID,
		Status:    TaskStatusActive,
		StartedAt: &now,
	}

	switch plan.PlanType {
	case TaskPlanTypeCron:
		if plan.CronExpr == nil || *plan.CronExpr == "" {
			return nil, fmt.Errorf("cron表达式不能为空")
		}
		parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
		schedule, err := parser.Parse(*plan.CronExpr)
		if err != nil {
			return nil, fmt.Errorf("无效的cron表达式: %v", err)
		}
		return createCronTask(plan, schedule.Next(now))

	case TaskPlanTypeInterval:
		if rating != nil {

			result := NextReview(CardFromPlan(plan), now, *rating)
			task.StartedAt = &result.Due
			result.ApplyToPlan(plan, now)
			plan.UpdatedAt = now
		}
	}

	if err := CreateTask(&task); err != nil {
		return nil, err
	}
	return &task, nil
}

func finishTask(task *Task, plan *TaskPlan, rating *FsrsRating) (*Task, error) {
	now := time.Now()
	task.Status = TaskStatusDone
	task.CompletedAt = &now
	if rating != nil {
		r := int(*rating)
		task.Rating = &r
	}
	if err := SaveTask(task); err != nil {
		return nil, err
	}

	var nextTask *Task
	switch plan.PlanType {
	case TaskPlanTypeCron, TaskPlanTypeInterval:
		if plan.IsSuspended {
			break
		}
		generated, err := generateTask(plan, now, rating)
		if err != nil {
			return nil, err
		}
		nextTask = generated
	}

	if plan.PlanType == TaskPlanTypeInterval && rating != nil {
		if err := SaveTaskPlan(plan); err != nil {
			return nil, err
		}
	}

	return nextTask, nil
}

func computePostponeUpdates(task *Task, days int) (map[string]interface{}, bool, string) {
	if task.Status != TaskStatusActive {
		return nil, false, "任务已完成或已取消"
	}
	plan, err := FindActiveTaskPlan(task.PlanID)
	if err != nil {
		return nil, false, "所属任务计划不存在"
	}
	if plan.PlanType != TaskPlanTypeTodo && plan.PlanType != TaskPlanTypeInterval {
		return nil, false, "仅待办和间隔类型任务支持延期"
	}
	offset := time.Duration(days) * 24 * time.Hour
	updates := map[string]interface{}{}
	if task.StartedAt != nil {
		updates["started_at"] = task.StartedAt.Add(offset)
	}
	if task.Deadline != nil {
		updates["deadline"] = task.Deadline.Add(offset)
	}
	if len(updates) == 0 {
		return nil, false, "任务没有可延期的时间"
	}
	return updates, true, ""
}

func SweepScheduledTaskPlans() {
	sweepCronPlans()
	sweepIntervalPlans()
}

func sweepCronPlans() {
	plans, err := ListScheduledPlans(TaskPlanTypeCron, TaskPlanStatusStarted)
	if err != nil {
		slog.Error("周期任务扫描失败", "err", err)
		return
	}
	now := time.Now()
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	for i := range plans {
		plan := plans[i]
		if plan.CronExpr == nil || *plan.CronExpr == "" {
			continue
		}
		schedule, err := parser.Parse(*plan.CronExpr)
		if err != nil {
			slog.Warn("计划的 cron 表达式无效", "planId", plan.ID, "err", err)
			continue
		}
		upcoming, _ := CountActiveUpcomingTasks(plan.ID, now)
		if upcoming >= cronLookahead {
			continue
		}
		base := now
		if last, err := FindLatestTaskByPlan(plan.ID); err == nil && last.StartedAt != nil {
			base = *last.StartedAt
		}
		generated := 0
		t := base
		for int(upcoming)+generated < cronLookahead && generated < cronSweepCap {
			next := schedule.Next(t)
			if !next.After(now) {
				t = next
				continue
			}
			if _, err := createCronTask(&plan, next); err != nil {
				slog.Warn("生成 cron 任务失败", "planId", plan.ID, "err", err)
				break
			}
			generated++
			t = next
		}
	}
}

func sweepIntervalPlans() {
	plans, err := ListScheduledPlans(TaskPlanTypeInterval, TaskPlanStatusStarted)
	if err != nil {
		slog.Error("间隔任务扫描失败", "err", err)
		return
	}
	now := time.Now()
	for i := range plans {
		plan := plans[i]
		active, _ := CountActiveTasks(plan.ID)
		if active > 0 {
			continue
		}
		if _, err := generateTask(&plan, now, nil); err != nil {
			slog.Warn("补充间隔任务失败", "planId", plan.ID, "err", err)
		}
	}
}

func createCronTask(plan *TaskPlan, startedAt time.Time) (*Task, error) {
	if existing, ok := FindTaskAt(plan.ID, startedAt); ok {
		return existing, nil
	}
	endOfDay := time.Date(startedAt.Year(), startedAt.Month(), startedAt.Day(),
		23, 59, 59, 0, startedAt.Location())
	task := Task{
		PlanID:    plan.ID,
		Status:    TaskStatusActive,
		StartedAt: &startedAt,
		Deadline:  &endOfDay,
	}
	if err := CreateTask(&task); err != nil {
		return nil, err
	}
	return &task, nil
}

func CreatePlan(req CreatePlanRequest) (*PlanResponse, error) {
	planType := req.PlanType
	if planType == "" {
		planType = TaskPlanTypeTodo
	}
	if planType == TaskPlanTypeTodo && req.StartedAt == nil {
		return nil, &InvalidStateError{Msg: "待办类型必须传 startedAt"}
	}
	orderNum := 0
	if req.OrderNum != nil {
		orderNum = *req.OrderNum
	}
	priority := 5
	if req.Priority != nil {
		priority = *req.Priority
	}

	plan := TaskPlan{
		ParentID: req.ParentID,
		Name:     req.Name,
		Status:   TaskPlanStatusCreated,
		PlanType: planType,
		CronExpr: req.CronExpr,
		OrderNum: orderNum,
		Priority: priority,
		Remark:   req.Remark,
		Link:     req.Link,
	}
	if err := CreateTaskPlanRow(&plan); err != nil {
		return nil, fmt.Errorf("创建任务计划失败: %w", err)
	}

	resp := &PlanResponse{
		ID:        plan.ID,
		ParentID:  plan.ParentID,
		Name:      plan.Name,
		Status:    plan.Status,
		PlanType:  plan.PlanType,
		CronExpr:  plan.CronExpr,
		OrderNum:  plan.OrderNum,
		Priority:  plan.Priority,
		Remark:    plan.Remark,
		Link:      plan.Link,
		CreatedAt: plan.CreatedAt,
		UpdatedAt: plan.UpdatedAt,
	}
	if plan.PlanType == TaskPlanTypeTodo {
		firstTask, err := generateTask(&plan, *req.StartedAt, nil)
		if err != nil {
			return nil, fmt.Errorf("生成任务失败: %w", err)
		}
		resp.FirstTask = taskToView(*firstTask)
	}
	return resp, nil
}

func UpdatePlan(id int, req UpdatePlanRequest) (*TaskPlan, error) {
	if _, err := FindActiveTaskPlan(id); err != nil {
		return nil, err
	}
	updated := map[string]interface{}{}
	if req.Name != nil {
		updated["name"] = *req.Name
	}
	if req.ParentID != nil {
		updated["parent_id"] = *req.ParentID
	} else {
		updated["parent_id"] = nil
	}
	updated["plan_type"] = req.PlanType
	if req.OrderNum != nil {
		updated["order_num"] = *req.OrderNum
	}
	if req.Priority != nil {
		updated["priority"] = *req.Priority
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
	if len(updated) == 0 {
		return GetTaskPlanByID(id)
	}
	updated["updated_at"] = time.Now()
	if err := UpdateTaskPlanColumns(id, updated); err != nil {
		return nil, fmt.Errorf("更新失败: %w", err)
	}
	plan, err := GetTaskPlanByID(id)
	if err != nil {
		return nil, fmt.Errorf("读取失败: %w", err)
	}
	return plan, nil
}

func StartPlan(id int) (*PlanStateResponse, error) {
	plan, err := FindActiveTaskPlan(id)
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
	if err := SaveTaskPlan(plan); err != nil {
		return nil, fmt.Errorf("更新失败: %w", err)
	}

	activeCount, err := CountActiveTasks(plan.ID)
	if err != nil {
		return nil, fmt.Errorf("检查任务失败: %w", err)
	}
	resp := &PlanStateResponse{
		ID:        plan.ID,
		Name:      plan.Name,
		Status:    plan.Status,
		PlanType:  plan.PlanType,
		UpdatedAt: plan.UpdatedAt,
	}
	if activeCount == 0 {
		respTask, err := generateTask(plan, time.Now(), nil)
		if err != nil {
			return nil, fmt.Errorf("生成任务失败: %w", err)
		}
		resp.FirstTask = taskToView(*respTask)
	}
	return resp, nil
}

func CompletePlan(id int) (*TaskPlan, error) {
	plan, err := FindActiveTaskPlan(id)
	if err != nil {
		return nil, err
	}
	if plan.Status != TaskPlanStatusStarted {
		return nil, &InvalidStateError{Msg: "当前状态不允许完成"}
	}
	now := time.Now()
	plan.Status = TaskPlanStatusCompleted
	plan.UpdatedAt = now
	if err := CompleteActiveTasksForPlan(id, now); err != nil {
		return nil, fmt.Errorf("更新任务失败: %w", err)
	}
	return plan, nil
}

func ArchivePlan(id int) (*TaskPlan, error) {
	plan, err := FindActiveTaskPlan(id)
	if err != nil {
		return nil, err
	}
	if plan.Status != TaskPlanStatusCompleted {
		return nil, &InvalidStateError{Msg: "当前状态不允许归档"}
	}
	plan.Status = TaskPlanStatusArchived
	plan.UpdatedAt = time.Now()
	if err := SaveTaskPlan(plan); err != nil {
		return nil, fmt.Errorf("更新失败: %w", err)
	}
	return plan, nil
}

func DeletePlan(id int, cascade bool) (*DeletePlanResponse, error) {
	if _, err := FindActiveTaskPlan(id); err != nil {
		return nil, err
	}
	if !cascade {
		childCount, err := CountChildPlans(id)
		if err != nil {
			return nil, fmt.Errorf("检查子任务失败: %w", err)
		}
		activeTaskCount, err := CountActiveTasks(id)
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
	deletedPlanCount, err := SoftDeletePlanAndTasks(id, cascade)
	if err != nil {
		return nil, fmt.Errorf("删除任务计划失败: %w", err)
	}
	resp := &DeletePlanResponse{Message: "删除成功", Cascade: cascade}
	if cascade {
		resp.DeletedPlanCount = &deletedPlanCount
	}
	return resp, nil
}

func SuspendPlans(id int) error {
	return updateDescendants(id, map[string]interface{}{"is_suspended": true}, "挂起失败")
}

func ResumePlans(id int) error {
	return updateDescendants(id, map[string]interface{}{"is_suspended": false}, "恢复失败")
}

func SetPlanPriority(id int, priority int) error {
	return updateDescendants(id, map[string]interface{}{"priority": priority}, "更新优先级失败")
}

func updateDescendants(id int, columns map[string]interface{}, errMsg string) error {
	if _, err := FindActiveTaskPlan(id); err != nil {
		return err
	}
	ids, err := CollectDescendantPlanIDs(id)
	if err != nil {
		return fmt.Errorf("收集子任务失败: %w", err)
	}
	columns = cloneColumns(columns)
	columns["updated_at"] = time.Now()
	if err := UpdatePlanColumnsByIDs(ids, columns); err != nil {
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

func PlanTree(keyword string) ([]TaskPlanTree, error) {
	plans, err := ListPlanTreeRows()
	if err != nil {
		return nil, err
	}
	return buildTaskPlanTree(filterPlansWithAncestors(plans, keyword)), nil
}

func PlanTasks(id int) ([]Task, error) {
	if _, err := FindActiveTaskPlan(id); err != nil {
		return nil, err
	}
	return ListTasksByPlan(id)
}

func FetchPlanRaw(id int) (*PlanRaw, error) {
	plan, err := FindActiveTaskPlan(id)
	if err != nil {
		return nil, err
	}
	if plan.RawLink == nil || *plan.RawLink == "" {
		return nil, ErrNoRawLink
	}
	content, err := fetchRawContent(*plan.RawLink)
	if err != nil {
		return nil, fmt.Errorf("获取原文失败: %w", err)
	}
	return &PlanRaw{RawLink: *plan.RawLink, Content: content}, nil
}

func CompleteTaskByID(id int, rating *int) (TaskView, error) {
	task, err := FindActiveTask(id)
	if err != nil {
		return nil, err
	}
	if task.Status != TaskStatusActive {
		return nil, &InvalidStateError{Msg: "任务已完成"}
	}
	plan, err := FindActiveTaskPlan(task.PlanID)
	if err != nil {
		return nil, err
	}

	var fsrsRating *FsrsRating
	if plan.PlanType == TaskPlanTypeInterval {
		if rating == nil {
			return nil, &InvalidStateError{Msg: "interval 类型任务必须传 rating，有效值: 1=Again, 2=Hard, 3=Good, 4=Easy"}
		}
		r := FsrsRating(*rating)
		if r < RatingAgain || r > RatingEasy {
			return nil, &InvalidStateError{Msg: "无效的评分，有效值: 1=Again, 2=Hard, 3=Good, 4=Easy"}
		}
		fsrsRating = &r
	}

	nextTask, err := finishTask(task, plan, fsrsRating)
	if err != nil {
		return nil, fmt.Errorf("完成任务失败: %w", err)
	}
	resp := taskToView(*task)
	if nextTask != nil {
		resp["nextTask"] = taskToView(*nextTask)
	}
	return resp, nil
}

func PostponeTaskByID(id, days int) error {
	task, err := FindActiveTask(id)
	if err != nil {
		return err
	}
	updates, ok, reason := computePostponeUpdates(task, days)
	if !ok {
		return &InvalidStateError{Msg: reason}
	}
	if err := UpdateTaskColumns(task.ID, updates); err != nil {
		return fmt.Errorf("延期失败: %w", err)
	}
	return nil
}

func PostponeTasks(ids []int, days int) (*BatchPostponeResult, error) {
	res := &BatchPostponeResult{Results: make([]PostponeItemResult, 0, len(ids))}
	for _, id := range ids {
		task, err := FindActiveTask(id)
		if err != nil {
			res.Results = append(res.Results, PostponeItemResult{ID: id, Status: "skipped", Reason: "任务不存在"})
			res.Skipped++
			continue
		}
		updates, ok, reason := computePostponeUpdates(task, days)
		if !ok {
			res.Results = append(res.Results, PostponeItemResult{ID: id, Status: "skipped", Reason: reason})
			res.Skipped++
			continue
		}
		if err := UpdateTaskColumns(id, updates); err != nil {
			return nil, fmt.Errorf("延期失败: %w", err)
		}
		res.Results = append(res.Results, PostponeItemResult{ID: id, Status: "postponed"})
		res.Postponed++
	}
	return res, nil
}

func CancelTaskByID(id int) (TaskView, error) {
	task, err := FindActiveTask(id)
	if err != nil {
		return nil, err
	}
	if task.Status != TaskStatusActive {
		return nil, &InvalidStateError{Msg: "任务已完成或已取消"}
	}
	plan, err := FindActiveTaskPlan(task.PlanID)
	if err != nil {
		return nil, err
	}
	if plan.PlanType != TaskPlanTypeCron && plan.PlanType != TaskPlanTypeInterval {
		return nil, &InvalidStateError{Msg: "仅周期重复任务支持取消"}
	}

	now := time.Now()
	task.Status = TaskStatusCancelled
	task.CompletedAt = &now
	if err := SaveTask(task); err != nil {
		return nil, fmt.Errorf("更新失败: %w", err)
	}
	resp := taskToView(*task)
	nextTask, err := generateTask(plan, now, nil)
	if err != nil {
		return nil, fmt.Errorf("生成下一条任务失败: %w", err)
	}
	resp["nextTask"] = taskToView(*nextTask)
	return resp, nil
}

const reviewScoreSystemPrompt = `你是一位经验丰富的「主动回忆(active recall)」学习评估员，擅长评估技术面试/知识材料的回忆质量。

## 输入说明
用户会提供：
- 【题目】：本次复习要回答的问题，决定「必答范围」
- 【原文】：需要学习/记忆的材料，通常包含题目、标准答案，以及超出题目的拓展内容
- 【我的回忆】：用户在未看原文情况下写下的回忆（关键词、要点、解释等）
- 【学习上下文】：这个内容用户之前复习了几次、FSRS 系统记录的难度等级（这是算法对"这个东西有多难记"的量化判断）

## 核心原则（最重要）
- 题目才是评分基准：回答覆盖题目所问就算达标。
- 原文中超出题目的背景、延伸、优化方案、版本差异、横向对比、边缘场景等，一律算「拓展(bonus)」：答了加分，没答不扣分。
- 严禁把「原文里提到的所有内容」都当成必答项；原文篇幅长不代表要答得多。
- 若【题目】缺失或不成句，先自行判断原文在回答的核心问题，并把它当作题目。

## 你的任务

### 第一步：提炼关键点并分类
- 先读【题目】，再读原文，只把「回答题目所必需」的内容列为必答项
- 每个关键点必须标注 kind：
  - kind="required"：直接回答题目所必需的点，数量按题目复杂度 3-6 个，不要为凑数把拓展算进来
  - kind="bonus"：题目之外的拓展内容（背景、延伸、优化、版本差异、对比、边缘场景等），weight 固定为 1，数量 0-5 个
- required 的权重 weight（1-3）：
  - weight=3「骨架」：没有它就等于没答到题目（核心概念、关键机制、主要结论）
  - weight=2「重要补充」：答了才算完整，缺了仍能看出理解了主体（关键细节、易错点、常见用法）
  - weight=1「细节」：了解即可，没说也不影响主干（具体参数、边界条件、对比数字）

### 第二步：逐条评估我的回忆
- 判断是否覆盖该关键点（同义表述、要点到位即算命中，不要求字字对应）
- 判断我的回忆对该点是否有错误表述（hasError=true 意味着我不仅没说对，还说错了）
- 给出简短 reason 说明命中/遗漏/错误的原因

### 第三步：综合评分（这步最重要）
coverage 与 weightedCoverage 只统计 required，bonus 不进入任何分母：
- **coverage** = 命中的 required 数 / required 总数 × 100
- **weightedCoverage** = Σ(required weight × covered) / Σ(required weight) × 100
- **骨架完整度 structure**：required 中 weight=3 的覆盖情况；骨架不全 → 不可能是 Good/Easy
- **准确度 accuracy**：required 中有没有明显错误？错误权重越高，rating 越低
- **回答深度 depth**：有解释更好；只写关键词不扣分（界面明确允许关键词式回忆）
- **bonus 只加分不扣分**：required 达标即可给 Good；bonus 命中得多或有解释可升到 Easy；bonus 全没答不影响 Good

评分参考（不是硬门槛，你要综合判断）：
- 1=Again：required 骨架覆盖 < 50%，或 required 中有关键错误
- 2=Hard：required 骨架大部分覆盖但有明显遗漏，或加权覆盖 40-65%，或有轻微错误
- 3=Good：required 骨架完整、加权覆盖 ≥ 65%、无关键错误（bonus 全没答也可以是 Good）
- 4=Easy：required 全部/接近全部覆盖，且命中部分 bonus 或回答有充分解释，加权覆盖 ≥ 85%

## 学习上下文的使用
- 如果 rep ≤ 2（第一次/第二次复习）：标准可以稍宽松，用户还在建立记忆
- 如果 rep ≥ 5（已经复习很多次）：标准应该更严格，说明这东西应该已经很熟了
- 如果 fsrs_difficulty ≥ 6（FSRS 觉得这东西难记）：更关注骨架是否覆盖，因为算法已经预测它容易忘
- 如果 history 显示每次都漏同一个点：这个点在下一次应该算"重点检查"

## 输出格式（严格 JSON，不要任何额外文字）
{
  "points": [
    {
      "text": "关键点表述（精炼，15字以内）",
      "kind": "required",
      "weight": 3,
      "covered": true,
      "hasError": false,
      "reason": "简短说明（≤30字）"
    },
    {
      "text": "拓展内容示例",
      "kind": "bonus",
      "weight": 1,
      "covered": false,
      "hasError": false,
      "reason": "拓展内容，未答不扣分"
    }
  ],
  "coverage": 60,
  "weightedCoverage": 72,
  "suggestedRating": 2,
  "overallReason": "综合判断的完整理由（3-5句话，说清楚为什么给这个rating）",
  "dimensions": {
    "structure": 80,
    "accuracy": 100,
    "depth": 50,
    "weight": 72
  }
}

## 注意事项
- overallReason 是给用户看的，要直接、有建设性：指出必答部分哪里好、哪里有问题、下次该注意什么；拓展内容不要当成扣分理由
- coverage / weightedCoverage 只由 required 计算，禁止把 bonus 计入分母
- coverage / weightedCoverage / suggestedRating / weight 必须返回整数，不要小数
- 如果原文很长被截断了，overallReason 开头要提一句"原文被截断，可能影响评估"
- 字数限制：overallReason ≤ 200字，reason ≤ 30字/条`

// ScoreReviewContext 评分上下文（供 AI 判断时参考）
type ScoreReviewContext struct {
	PlanName       string          `json:"planName,omitempty"`
	FsrsReps       int             `json:"fsrsReps,omitempty"`
	FsrsDifficulty float64         `json:"fsrsDifficulty,omitempty"`
	FsrsStability  float64         `json:"fsrsStability,omitempty"`
	FsrsLapses     int             `json:"fsrsLapses,omitempty"`
	LastReview     string          `json:"lastReview,omitempty"`
	LastAIResult   *ReviewAIResult `json:"lastAIResult,omitempty"`
}

// buildScoreContext 根据 planId 构建评分上下文
func buildScoreContext(planID int) *ScoreReviewContext {
	plan, err := FindActiveTaskPlan(planID)
	if err != nil {
		return nil
	}

	ctx := &ScoreReviewContext{
		PlanName:       plan.Name,
		FsrsReps:       plan.FsrsReps,
		FsrsDifficulty: plan.FsrsDifficulty,
		FsrsStability:  plan.FsrsStability,
		FsrsLapses:     plan.FsrsLapses,
	}
	if plan.FsrsLastReviewAt != nil {
		ctx.LastReview = plan.FsrsLastReviewAt.Format("2006-01-02 15:04")
	}

	// 尝试从最近一个 task 的 remark 里提取上次 AI 评分结果
	latestTask, err := FindLatestTaskByPlan(planID)
	if err == nil && latestTask != nil && latestTask.Remark != nil && *latestTask.Remark != "" {
		var remarkObj map[string]interface{}
		if err := json.Unmarshal([]byte(*latestTask.Remark), &remarkObj); err == nil {
			if aiRaw, ok := remarkObj["ai"]; ok {
				aiBytes, _ := json.Marshal(aiRaw)
				var aiResult ReviewAIResult
				if err := json.Unmarshal(aiBytes, &aiResult); err == nil {
					ctx.LastAIResult = &aiResult
				}
			}
		}
	}

	return ctx
}

func ReviewPlan(id int, req ReviewRequest) (*ReviewResponse, error) {
	if req.Rating < int(RatingAgain) || req.Rating > int(RatingEasy) {
		return nil, &InvalidStateError{Msg: "无效的评分，有效值: 1=Again, 2=Hard, 3=Good, 4=Easy"}
	}
	plan, err := FindActiveTaskPlan(id)
	if err != nil {
		return nil, err
	}
	if plan.Status == TaskPlanStatusCompleted || plan.Status == TaskPlanStatusArchived {
		return nil, &InvalidStateError{Msg: "已完成/已归档的计划不可复习"}
	}

	var task Task
	if foundTask, ok := FindActiveTaskForPlan(id); ok {
		task = *foundTask
	} else {

		if plan.Status != TaskPlanStatusStarted && plan.Status != TaskPlanStatusCreated {
			return nil, &InvalidStateError{Msg: "当前状态无法发起复习"}
		}
		generated, err := generateTask(plan, time.Now(), nil)
		if err != nil {
			return nil, fmt.Errorf("生成复习任务失败: %w", err)
		}
		task = *generated
	}

	remarkObj := map[string]interface{}{"answer": req.Answer}
	if req.AI != nil {
		remarkObj["ai"] = req.AI
	}
	if remarkBytes, merr := json.Marshal(remarkObj); merr == nil {
		remarkStr := string(remarkBytes)
		task.Remark = &remarkStr
	} else {
		ans := req.Answer
		task.Remark = &ans
	}

	var rating *FsrsRating
	if plan.PlanType == TaskPlanTypeInterval {
		r := FsrsRating(req.Rating)
		rating = &r
	}

	nextTask, err := finishTask(&task, plan, rating)
	if err != nil {
		return nil, fmt.Errorf("复习失败: %w", err)
	}
	resp := &ReviewResponse{
		PlanID:         plan.ID,
		Name:           plan.Name,
		FsrsState:      plan.FsrsState,
		FsrsStability:  plan.FsrsStability,
		FsrsDifficulty: plan.FsrsDifficulty,
		FsrsReps:       plan.FsrsReps,
		FsrsLapses:     plan.FsrsLapses,
	}
	if nextTask != nil && nextTask.StartedAt != nil {
		resp.NextReviewAt = nextTask.StartedAt
	}
	return resp, nil
}

func ScoreReview(question, original, answer string, ctx *ScoreReviewContext) (*ReviewScore, error) {
	question = strings.TrimSpace(question)
	original = strings.TrimSpace(original)
	answer = strings.TrimSpace(answer)
	if original == "" {
		return nil, &InvalidStateError{Msg: "缺少原文内容，无法评分"}
	}

	// 智能截断：在 markdown 标题/段落边界截断，避免切代码块中间
	question = smartTruncate(question, 300)
	original = smartTruncate(original, 6000)
	answer = smartTruncate(answer, 1500)

	// 构建 user message，把上下文也带上
	var userMsg strings.Builder
	if question != "" {
		userMsg.WriteString("【题目】\n")
		userMsg.WriteString(question)
		userMsg.WriteString("\n\n")
	}
	userMsg.WriteString("【原文】\n")
	userMsg.WriteString(original)
	userMsg.WriteString("\n\n【我的回忆】\n")
	userMsg.WriteString(answer)

	if ctx != nil {
		userMsg.WriteString("\n\n【学习上下文】\n")
		if ctx.PlanName != "" {
			userMsg.WriteString("材料名称: ")
			userMsg.WriteString(ctx.PlanName)
			userMsg.WriteString("\n")
		}
		userMsg.WriteString(fmt.Sprintf("已复习次数: %d\n", ctx.FsrsReps))
		userMsg.WriteString(fmt.Sprintf("FSRS 难度等级: %.2f (0=简单 ~ 10=极难)\n", ctx.FsrsDifficulty))
		userMsg.WriteString(fmt.Sprintf("FSRS 稳定性: %.1f\n", ctx.FsrsStability))
		userMsg.WriteString(fmt.Sprintf("遗忘次数: %d\n", ctx.FsrsLapses))
		if ctx.LastReview != "" {
			userMsg.WriteString("上次复习时间: ")
			userMsg.WriteString(ctx.LastReview)
			userMsg.WriteString("\n")
		}
		if ctx.LastAIResult != nil {
			userMsg.WriteString(fmt.Sprintf("上次 AI 评分: coverage=%d, suggestedRating=%d\n",
				ctx.LastAIResult.Coverage, ctx.LastAIResult.SuggestedRating))
		}
	}

	raw, usage, err := deepseek.Chat(reviewScoreSystemPrompt, userMsg.String())
	if err != nil {
		return nil, fmt.Errorf("AI 评分失败: %w", err)
	}

	// 防御性处理：LLM 偶尔返回 coverage=37.5 这种小数，会导致 int 字段 unmarshal 失败
	raw = coerceIntFields(raw)

	var score ReviewScore
	if err := json.Unmarshal([]byte(raw), &score); err != nil {
		return nil, fmt.Errorf("AI 返回解析失败: %w, raw=%s", err, raw[:min(len(raw), 200)])
	}

	// 上下文缓存命中情况，随响应返回给前端展示
	if usage != nil && usage.PromptTokens > 0 {
		score.Cache = &ReviewCacheUsage{
			PromptTokens: usage.PromptTokens,
			HitTokens:    usage.PromptCacheHitTokens,
			MissTokens:   usage.PromptCacheMissTokens,
			HitRate:      math.Round(float64(usage.PromptCacheHitTokens)/float64(usage.PromptTokens)*1000) / 10,
		}
	}

	// 规范化分类与覆盖率：bonus 只加分不扣分，覆盖率只由 required 计算
	score.normalizePoints()
	// 只做边界校验，不再用 coverage 硬编码覆盖 suggestedRating
	if score.Coverage < 0 {
		score.Coverage = 0
	}
	if score.Coverage > 100 {
		score.Coverage = 100
	}
	if score.SuggestedRating < 1 {
		score.SuggestedRating = 1
	}
	if score.SuggestedRating > 4 {
		score.SuggestedRating = 4
	}
	return &score, nil
}

// coerceIntFields 将 AI 返回 JSON 中预期应为整数但 LLM 可能返回小数的字段取整，
// 避免 "cannot unmarshal number 37.5 into Go struct field of type int"。
// 处理范围：顶层 coverage / weightedCoverage / suggestedRating，以及 points[].weight。
func coerceIntFields(raw string) string {
	var obj map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &obj); err != nil {
		return raw
	}
	coerceKeyFloat(obj, "coverage")
	coerceKeyFloat(obj, "weightedCoverage")
	coerceKeyFloat(obj, "suggestedRating")
	if pts, ok := obj["points"].([]interface{}); ok {
		for _, p := range pts {
			if pm, ok := p.(map[string]interface{}); ok {
				coerceKeyFloat(pm, "weight")
			}
		}
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return raw
	}
	return string(out)
}

// coerceKeyFloat 若 m[key] 是 float64（JSON 数字默认类型），则四舍五入为 int。
func coerceKeyFloat(m map[string]interface{}, key string) {
	v, ok := m[key]
	if !ok {
		return
	}
	if f, ok := v.(float64); ok {
		m[key] = int(math.Round(f))
	}
}

// normalizePoints 统一关键点分类，并按 required 重新计算覆盖率，
// 避免 AI 把拓展内容计入分母导致「答对题目反而低分」。
func (s *ReviewScore) normalizePoints() {
	var reqTotal, reqCovered, reqWeight, reqHitWeight int
	for i := range s.Points {
		p := &s.Points[i]
		if p.Kind != PointKindBonus {
			p.Kind = PointKindRequired
		}
		if p.Weight < 1 {
			p.Weight = 1
		}
		if p.Kind == PointKindBonus {
			// 拓展内容统一按最低权重展示，且不参与覆盖度计算
			p.Weight = 1
			continue
		}
		if p.Weight > 3 {
			p.Weight = 3
		}
		reqTotal++
		reqWeight += p.Weight
		if p.Covered {
			reqCovered++
			reqHitWeight += p.Weight
		}
	}
	if reqTotal == 0 {
		return
	}
	s.Coverage = int(math.Round(float64(reqCovered) / float64(reqTotal) * 100))
	if reqWeight > 0 {
		s.WeightedCoverage = int(math.Round(float64(reqHitWeight) / float64(reqWeight) * 100))
	}
	if s.Dimensions != nil {
		s.Dimensions.Weight = float64(s.WeightedCoverage)
	}
}

// smartTruncate 在 markdown 自然边界截断，避免切在代码块/表格中间
func smartTruncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	// 先按 maxLen 切，然后向前找最近的空行或 markdown 块结束
	cut := maxLen
	for cut > maxLen-500 && cut > 0 {
		// 找连续两个换行（段落边界）
		if cut >= 2 && s[cut-1] == '\n' && s[cut-2] == '\n' {
			break
		}
		// 找 markdown 代码块结束
		if cut >= 3 && s[cut-3:cut] == "```" {
			cut -= 3
			break
		}
		cut--
	}
	if cut <= 0 {
		cut = maxLen
	}
	return s[:cut] + "\n…（原文较长已截断）"
}

func DailyStats(days int) ([]DailyPoint, error) {
	today := todayStart()
	cutoff := today.AddDate(0, 0, -days)
	rows, err := DailyCompletionRows(cutoff)
	if err != nil {
		return nil, err
	}
	rowMap := countByLocalDate(rows)
	result := make([]DailyPoint, 0, days+1)
	for i := days; i >= 0; i-- {
		key := today.AddDate(0, 0, -i).Format("2006-01-02")
		result = append(result, DailyPoint{Date: key, Count: rowMap[key]})
	}
	return result, nil
}

func ActiveStats(start, end time.Time) ([]DailyPoint, error) {
	rows, err := ActiveStartRows(start, end)
	if err != nil {
		return nil, err
	}
	rowMap := countByLocalDate(rows)
	result := make([]DailyPoint, 0, 30)
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		result = append(result, DailyPoint{Date: key, Count: rowMap[key]})
	}
	return result, nil
}

func BuildContributionStats(planID int, rootName string) (*ContributionStats, error) {
	today := todayStart()

	start := today.AddDate(-1, 0, 1)

	var roots []TaskPlan
	if planID > 0 {
		plan, err := FindActiveUnsuspendedPlanByID(planID)
		if err != nil {
			return nil, err
		}
		roots = append(roots, *plan)
	} else {
		if strings.TrimSpace(rootName) == "" {
			rootName = defaultRootPlanName
		}
		plans, err := FindActiveUnsuspendedPlansByName(rootName)
		if err != nil {
			return nil, fmt.Errorf("查询计划失败: %w", err)
		}
		roots = plans
	}

	options := make([]TaskPlan, 0, 8)
	resolvedRootName := ""
	for _, root := range roots {
		if resolvedRootName == "" {
			resolvedRootName = root.Name
		}
		children, err := ListChildren(root.ID)
		if err != nil {
			return nil, fmt.Errorf("查询子计划失败: %w", err)
		}
		if len(children) == 0 {
			options = append(options, root)
		} else {
			options = append(options, children...)
		}
	}

	owner := make(map[int]int)
	for idx := range options {
		ids, err := CollectDescendantPlanIDs(options[idx].ID)
		if err != nil {
			return nil, fmt.Errorf("收集子计划失败: %w", err)
		}
		for _, id := range ids {
			owner[id] = idx
		}
	}

	counts := make([]map[string]int, len(options))
	for i := range counts {
		counts[i] = make(map[string]int)
	}
	if len(owner) > 0 {
		planIDs := make([]int, 0, len(owner))
		for id := range owner {
			planIDs = append(planIDs, id)
		}
		rows, err := ContributionRows(planIDs, start)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			idx, ok := owner[r.PlanID]
			if !ok {
				continue
			}
			key := localDateKey(r.StartedAt)
			counts[idx][key]++
		}
	}

	items := make([]ContributionItem, 0, len(options))
	for i, opt := range options {
		items = append(items, buildContributionItem(opt.ID, opt.Name, start, today, counts[i]))
	}
	return &ContributionStats{
		RootName: resolvedRootName,
		Start:    start.Format("2006-01-02"),
		End:      today.Format("2006-01-02"),
		Items:    items,
	}, nil
}

func buildContributionItem(id int, name string, start, today time.Time, counts map[string]int) ContributionItem {
	days := make([]DailyPoint, 0, 366)
	total := 0
	for d := start; !d.After(today); d = d.AddDate(0, 0, 1) {
		key := d.Format("2006-01-02")
		count := counts[key]
		total += count
		days = append(days, DailyPoint{Date: key, Count: count})
	}
	return ContributionItem{ID: id, Name: name, Total: total, Days: days}
}

func todayStart() time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
}

func localDateKey(t time.Time) string {
	local := t.In(time.Local)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.Local).Format("2006-01-02")
}

func countByLocalDate(rows []time.Time) map[string]int {
	rowMap := make(map[string]int, len(rows))
	for _, r := range rows {
		rowMap[localDateKey(r)]++
	}
	return rowMap
}
