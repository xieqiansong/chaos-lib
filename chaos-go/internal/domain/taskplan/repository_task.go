package taskplan

import (
	"context"
	"errors"
	"time"

	"chaos-go/internal/framework/pagination"
	"gorm.io/gorm"
)

func FindActiveTask(ctx context.Context, id int) (*Task, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var task Task
	if err := g.Where("id = ?", id).First(&task).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTaskNotFound
		}
		return nil, err
	}
	return &task, nil
}

func FindActiveTaskForPlan(ctx context.Context, planID int) (*Task, bool) {
	g, err := db(ctx)
	if err != nil {
		return nil, false
	}
	var task Task
	if err := g.Where("plan_id = ? AND status = ?", planID, TaskStatusActive).First(&task).Error; err != nil {
		return nil, false
	}
	return &task, true
}

func FindTaskAt(ctx context.Context, planID int, t time.Time) (*Task, bool) {
	g, err := db(ctx)
	if err != nil {
		return nil, false
	}
	var task Task
	if err := g.Where("plan_id = ? AND started_at = ?", planID, t).First(&task).Error; err != nil {
		return nil, false
	}
	return &task, true
}

func SaveTask(ctx context.Context, task *Task) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Save(task).Error
}

func UpdateTaskColumns(ctx context.Context, id int, updates map[string]interface{}) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Model(&Task{}).Where("id = ?", id).Updates(updates).Error
}

func CreateTask(ctx context.Context, task *Task) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Create(task).Error
}

func ListTasksByPlan(ctx context.Context, planID int) ([]Task, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var tasks []Task
	if err := g.Where("plan_id = ?", planID).Order("created_at DESC, id DESC").Find(&tasks).Error; err != nil {
		return nil, err
	}
	return tasks, nil
}

func CompleteActiveTasksForPlan(ctx context.Context, planID int, now time.Time) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	tx := g.Begin()
	if err := tx.Model(&Task{}).Where("plan_id = ? AND status = ?", planID, TaskStatusActive).
		Updates(map[string]interface{}{"status": TaskStatusDone, "completed_at": now}).Error; err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Model(&TaskPlan{}).Where("id = ?", planID).
		Updates(map[string]interface{}{"status": TaskPlanStatusCompleted, "updated_at": now}).Error; err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit().Error
}

func SoftDeletePlanAndTasks(ctx context.Context, planID int, cascade bool) (int, error) {
	g, err := db(ctx)
	if err != nil {
		return 0, err
	}
	now := time.Now()
	if cascade {
		ids, err := CollectDescendantPlanIDs(ctx, planID)
		if err != nil {
			return 0, err
		}
		tx := g.Begin()
		if len(ids) > 0 {
			if err := tx.Where("plan_id IN ?", ids).Delete(&Task{}).Error; err != nil {
				tx.Rollback()
				return 0, err
			}
		}
		if err := tx.Model(&TaskPlan{}).Where("id IN ?", ids).
			Updates(map[string]interface{}{"is_deleted": 1, "updated_at": now}).Error; err != nil {
			tx.Rollback()
			return 0, err
		}
		if err := tx.Commit().Error; err != nil {
			return 0, err
		}
		return len(ids), nil
	}
	tx := g.Begin()
	if err := tx.Where("plan_id = ?", planID).Delete(&Task{}).Error; err != nil {
		tx.Rollback()
		return 0, err
	}
	if err := tx.Model(&TaskPlan{}).Where("id = ?", planID).
		Updates(map[string]interface{}{"is_deleted": 1, "updated_at": now}).Error; err != nil {
		tx.Rollback()
		return 0, err
	}
	return 0, tx.Commit().Error
}

func ListScheduledPlans(ctx context.Context, planType TaskPlanType, status TaskPlanStatus) ([]TaskPlan, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var plans []TaskPlan
	if err := g.Where("plan_type = ? AND status = ? AND is_suspended = ?",
		planType, status, false).Find(&plans).Error; err != nil {
		return nil, err
	}
	return plans, nil
}

func CountActiveUpcomingTasks(ctx context.Context, planID int, now time.Time) (int64, error) {
	g, err := db(ctx)
	if err != nil {
		return 0, err
	}
	var c int64
	if err := g.Model(&Task{}).
		Where("plan_id = ? AND status = ? AND started_at > ?", planID, TaskStatusActive, now).
		Count(&c).Error; err != nil {
		return 0, err
	}
	return c, nil
}

func FindLatestTaskByPlan(ctx context.Context, planID int) (*Task, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var last Task
	if err := g.Where("plan_id = ?", planID).Order("started_at DESC").First(&last).Error; err != nil {
		return nil, err
	}
	return &last, nil
}

func QueryPendingTasks(ctx context.Context, now time.Time, early bool, planID int, name string, lastReviewDaysAgo int, sort, order string, q pagination.Query) ([]PendingTask, int64, error) {
	return QueryPendingTasksFiltered(ctx, now, PendingTaskFilter{
		Early:             early,
		PlanID:            planID,
		Name:              name,
		LastReviewDaysAgo: lastReviewDaysAgo,
		Sort:              sort,
		Order:             order,
	}, q)
}

// QueryPendingTasksFiltered 按分域字段过滤待办任务；PendingTaskFilter 中的空值表示不过滤。
func QueryPendingTasksFiltered(ctx context.Context, now time.Time, filter PendingTaskFilter, q pagination.Query) ([]PendingTask, int64, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, 0, err
	}
	base := g.Table("tasks").
		Joins("JOIN task_plans ON task_plans.id = tasks.plan_id").
		Where("tasks.status = ?", TaskStatusActive).
		Where("tasks.is_deleted = ?", 0).
		Where("task_plans.is_deleted = ?", 0).
		Where("task_plans.is_suspended = ?", false)

	if !filter.Early {
		base = base.Where("(tasks.started_at IS NULL OR tasks.started_at <= ?)", now)
	}
	if filter.PlanID > 0 {
		ids, err := CollectDescendantPlanIDs(ctx, filter.PlanID)
		if err != nil {
			return nil, 0, err
		}
		base = base.Where("tasks.plan_id IN ?", ids)
	}
	if filter.Name != "" {
		base = base.Where("task_plans.name LIKE ?", "%"+filter.Name+"%")
	}
	// 上次复习时间筛选：-1=仅未复习，>=0=早于 N 天前复习过的
	if filter.LastReviewDaysAgo == -1 {
		base = base.Where("task_plans.fsrs_last_review_at IS NULL")
	} else if filter.LastReviewDaysAgo > 0 {
		cutoff := now.AddDate(0, 0, -filter.LastReviewDaysAgo)
		base = base.Where("task_plans.fsrs_last_review_at IS NULL OR task_plans.fsrs_last_review_at <= ?", cutoff)
	}
	if filter.Domain != "" {
		base = base.Where("task_plans.domain = ?", filter.Domain)
	}
	if filter.WorkflowState != "" {
		base = base.Where("task_plans.workflow_state = ?", filter.WorkflowState)
	}
	if filter.PriorityLevel != "" {
		base = base.Where("task_plans.priority_level = ?", filter.PriorityLevel)
	}
	if filter.MasteryMin != nil {
		base = base.Where("task_plans.mastery IS NOT NULL AND task_plans.mastery >= ?", *filter.MasteryMin)
	}
	if filter.MasteryMax != nil {
		base = base.Where("task_plans.mastery IS NOT NULL AND task_plans.mastery <= ?", *filter.MasteryMax)
	}

	orderClause := "task_plans.priority DESC, tasks.deadline ASC NULLS LAST, tasks.started_at ASC"
	if filter.Sort != "" {
		allowed := map[string]string{
			"started_at": "tasks.started_at",
			"deadline":   "tasks.deadline",
			"plan_name":  "task_plans.name",
			"due_at":     "task_plans.due_at",
		}
		if col, ok := allowed[filter.Sort]; ok {
			dir := "ASC"
			if filter.Order == "desc" {
				dir = "DESC"
			}
			if filter.Sort == "deadline" || filter.Sort == "due_at" {
				col += " NULLS LAST"
			}
			orderClause = col + " " + dir
		}
	}

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []struct {
		Task
		PlanName         string         ``
		PlanType         TaskPlanType   ``
		PlanLink         *string        ``
		PlanRawLink      *string        ``
		ContentSize      int            ``
		FsrsReps         int            ``
		FsrsLastReviewAt *time.Time     `` // GORM 默认映射列名 fsrs_last_review_at → FsrsLastReviewAt
		Domain           TaskPlanDomain ``
		WorkflowState    *string        ``
		PriorityLevel    *string        ``
		DueAt            *time.Time     ``
		Mastery          *int           ``
		MetaRaw          *string        ``
	}
	if err := base.
		Select("tasks.*, task_plans.name AS plan_name, task_plans.plan_type AS plan_type, task_plans.link AS plan_link, task_plans.raw_link AS plan_raw_link, task_plans.content_size, task_plans.fsrs_reps, task_plans.fsrs_last_review_at, task_plans.domain AS domain, task_plans.workflow_state AS workflow_state, task_plans.priority_level AS priority_level, task_plans.due_at AS due_at, task_plans.mastery AS mastery, task_plans.meta AS meta_raw").
		Order(orderClause).
		Scopes(q.Scope).
		Find(&rows).Error; err != nil {
		return nil, 0, err
	}

	result := make([]PendingTask, 0, len(rows))
	for _, row := range rows {
		item := PendingTask{
			Task:           row.Task,
			PlanName:       row.PlanName,
			PlanType:       row.PlanType,
			Domain:         row.Domain,
			WorkflowState:  row.WorkflowState,
			PriorityLevel:  row.PriorityLevel,
			DueAt:          row.DueAt,
			Mastery:        row.Mastery,
			Link:           row.PlanLink,
			RawLink:        row.PlanRawLink,
			ContentSize:    row.ContentSize,
			FsrsReps:       row.FsrsReps,
			FsrsLastReview: row.FsrsLastReviewAt,
			IsOverdue:      row.Deadline != nil && now.After(*row.Deadline),
		}
		if row.MetaRaw != nil && *row.MetaRaw != "" {
			meta := decodePlanMeta(row.MetaRaw)
			item.Meta = &meta
		}
		result = append(result, item)
	}
	return result, total, nil
}

func DailyCompletionRows(ctx context.Context, cutoff time.Time) ([]time.Time, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	type Row struct {
		CompletedAt time.Time
	}
	var rows []Row
	if err := g.Table("tasks").
		Select("completed_at").
		Joins("JOIN task_plans ON task_plans.id = tasks.plan_id").
		Where("tasks.status = ? AND tasks.is_deleted = ? AND tasks.completed_at IS NOT NULL AND tasks.completed_at >= ?",
			TaskStatusDone, 0, cutoff).
		Where("task_plans.is_suspended = ?", false).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]time.Time, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.CompletedAt)
	}
	return out, nil
}

func ActiveStartRows(ctx context.Context, start, end time.Time) ([]time.Time, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	type Row struct {
		StartedAt time.Time
	}
	var rows []Row
	if err := g.Table("tasks").
		Select("started_at").
		Joins("JOIN task_plans ON task_plans.id = tasks.plan_id").
		Where("tasks.status = ? AND tasks.is_deleted = ? AND tasks.started_at IS NOT NULL AND tasks.started_at >= ? AND tasks.started_at < ?",
			TaskStatusActive, 0, start, end.AddDate(0, 0, 1)).
		Where("task_plans.is_suspended = ?", false).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]time.Time, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.StartedAt)
	}
	return out, nil
}

type ContributionRow struct {
	PlanID    int
	StartedAt time.Time
}

func ContributionRows(ctx context.Context, planIDs []int, start time.Time) ([]ContributionRow, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []ContributionRow
	if err := g.Table("tasks").
		Select("tasks.plan_id, tasks.started_at").
		Where("tasks.status = ? AND tasks.is_deleted = ? AND tasks.started_at IS NOT NULL AND tasks.started_at >= ?",
			TaskStatusDone, 0, start).
		Where("tasks.plan_id IN ?", planIDs).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func FindActiveUnsuspendedPlanByID(ctx context.Context, id int) (*TaskPlan, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var plan TaskPlan
	if err := g.Where("id = ? AND is_suspended = ?", id, false).First(&plan).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPlanNotFound
		}
		return nil, err
	}
	return &plan, nil
}

func FindActiveUnsuspendedPlansByName(ctx context.Context, name string) ([]TaskPlan, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var plans []TaskPlan
	if err := g.Where("name = ? AND is_suspended = ?", name, false).Find(&plans).Error; err != nil {
		return nil, err
	}
	return plans, nil
}

func ListChildren(ctx context.Context, planID int) ([]TaskPlan, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var children []TaskPlan
	if err := g.Where("parent_id = ? AND is_suspended = ?", planID, false).
		Order("order_num ASC, id ASC").Find(&children).Error; err != nil {
		return nil, err
	}
	return children, nil
}
