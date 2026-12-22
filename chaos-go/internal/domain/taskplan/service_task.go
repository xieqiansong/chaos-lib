package taskplan

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/robfig/cron/v3"
)

const (
	cronLookahead = 1
	cronSweepCap  = 50
)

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

	case TaskPlanTypeRevisit:
		// 首次生成立即可读；下一次由 generateRevisitTask(advance=true) 按固定间隔排期。
		return generateRevisitTask(plan, now, false)
	}

	if err := CreateTask(&task); err != nil {
		return nil, err
	}
	return &task, nil
}

// revisitDue 计算固定间隔重读的下一次开始时间。
// 任一间隔分量 > 0 即累加，全部缺省时回退到 30 天。
func revisitDue(plan *TaskPlan, now time.Time) time.Time {
	days, hours, minutes := 0, 0, 0
	if plan.IntervalDays != nil && *plan.IntervalDays > 0 {
		days = *plan.IntervalDays
	}
	if plan.IntervalHour != nil && *plan.IntervalHour > 0 {
		hours = *plan.IntervalHour
	}
	if plan.IntervalMinute != nil && *plan.IntervalMinute > 0 {
		minutes = *plan.IntervalMinute
	}
	d := time.Duration(days)*24*time.Hour + time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute
	if d <= 0 {
		d = 30 * 24 * time.Hour
	}
	return now.Add(d).Truncate(time.Second)
}

// generateRevisitTask 生成一条固定间隔重读任务。
// advance=false 用于首次开启（立即可读）；advance=true 用于完成/取消后按间隔排下一次。
func generateRevisitTask(plan *TaskPlan, now time.Time, advance bool) (*Task, error) {
	start := now.Truncate(time.Second)
	if advance {
		start = revisitDue(plan, now)
	}
	task := Task{
		PlanID:    plan.ID,
		Status:    TaskStatusActive,
		StartedAt: &start,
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

	case TaskPlanTypeRevisit:
		if plan.IsSuspended {
			break
		}
		// 固定间隔重读：不评分、不写 FSRS，仅按间隔排下一次。
		generated, err := generateRevisitTask(plan, now, true)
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
	if plan.PlanType != TaskPlanTypeTodo && plan.PlanType != TaskPlanTypeInterval && plan.PlanType != TaskPlanTypeRevisit {
		return nil, false, "仅待办、间隔和重读类型任务支持延期"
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
	sweepRevisitPlans()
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

func sweepRevisitPlans() {
	plans, err := ListScheduledPlans(TaskPlanTypeRevisit, TaskPlanStatusStarted)
	if err != nil {
		slog.Error("重读任务扫描失败", "err", err)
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
			slog.Warn("补充重读任务失败", "planId", plan.ID, "err", err)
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
