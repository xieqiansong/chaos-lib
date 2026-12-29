package taskflow

import (
	"context"
	"errors"
	"time"

	"chaos-go/internal/framework/pagination"
	"gorm.io/gorm"
)

// ---------- 实例基础 ----------

func FindOccurrence(ctx context.Context, id int) (*Occurrence, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var o Occurrence
	if err := g.First(&o, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrOccurrenceNotFound
		}
		return nil, err
	}
	return &o, nil
}

func CreateOccurrence(ctx context.Context, o *Occurrence) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Create(o).Error
}

func SaveOccurrence(ctx context.Context, o *Occurrence) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Save(o).Error
}

func UpdateOccurrenceColumns(ctx context.Context, id int, updates map[string]any) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Model(&Occurrence{}).Where("id = ?", id).Updates(updates).Error
}

func CountOccurrencesByTask(ctx context.Context, taskID int) (int64, error) {
	g, err := db(ctx)
	if err != nil {
		return 0, err
	}
	var c int64
	err = g.Model(&Occurrence{}).Where("task_id = ?", taskID).Count(&c).Error
	return c, err
}

// CountFutureOccurrences 排期在未来的待做实例数（巡检 lookahead 用）。
func CountFutureOccurrences(ctx context.Context, taskID int, now time.Time) (int64, error) {
	g, err := db(ctx)
	if err != nil {
		return 0, err
	}
	var c int64
	err = g.Model(&Occurrence{}).
		Where("task_id = ? AND status IN ? AND scheduled_at > ?",
			taskID, []OccurrenceStatus{OccScheduled, OccInProgress}, now).
		Count(&c).Error
	return c, err
}

// CountPendingOccurrences 全部待做实例数（含逾期）。
// manual/interval/fsrs 的不变式是「至多一条待做」，巡检据此跳过，避免与迁移保留的逾期实例重复。
func CountPendingOccurrences(ctx context.Context, taskID int) (int64, error) {
	g, err := db(ctx)
	if err != nil {
		return 0, err
	}
	var c int64
	err = g.Model(&Occurrence{}).
		Where("task_id = ? AND status IN ?", taskID, []OccurrenceStatus{OccScheduled, OccInProgress}).
		Count(&c).Error
	return c, err
}

// FindOccurrenceAt 幂等检查：同一任务同一排期时间是否已有有效实例。
// 已取消 / 已跳过的不算数——取消后巡检应能在同一触发点重新生成。
func FindOccurrenceAt(ctx context.Context, taskID int, at time.Time) (*Occurrence, bool) {
	g, err := db(ctx)
	if err != nil {
		return nil, false
	}
	var o Occurrence
	if err := g.Where("task_id = ? AND scheduled_at = ? AND status NOT IN ?",
		taskID, at, []OccurrenceStatus{OccCancelled, OccSkipped}).First(&o).Error; err != nil {
		return nil, false
	}
	return &o, true
}

// FindLatestOccurrenceByTask 最近排期的实例（巡检基准时间用）。
func FindLatestOccurrenceByTask(ctx context.Context, taskID int) (*Occurrence, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var o Occurrence
	if err := g.Where("task_id = ?", taskID).Order("scheduled_at DESC, id DESC").First(&o).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &o, nil
}

func ListOccurrencesByTask(ctx context.Context, taskID int, limit int) ([]Occurrence, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var rows []Occurrence
	if err := g.Where("task_id = ?", taskID).Order("scheduled_at DESC, id DESC").
		Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// CancelPendingOccurrencesForTask 任务终结时取消其全部待做实例（单向投影的一部分）。
func CancelPendingOccurrencesForTask(ctx context.Context, taskID int, now time.Time) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Model(&Occurrence{}).
		Where("task_id = ? AND status IN ?", taskID, []OccurrenceStatus{OccScheduled, OccInProgress}).
		Updates(map[string]any{"status": OccCancelled, "completed_at": now, "updated_at": now}).Error
}

// UpdatePendingDeadlinesForTask 任务 DueAt 变更时单向同步待做实例的截止时间。
func UpdatePendingDeadlinesForTask(ctx context.Context, taskID int, deadline time.Time, now time.Time) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Model(&Occurrence{}).
		Where("task_id = ? AND status IN ?", taskID, []OccurrenceStatus{OccScheduled, OccInProgress}).
		Updates(map[string]any{"deadline": deadline, "updated_at": now}).Error
}

// SoftDeleteOccurrencesByTasks 软删指定任务的全部实例（任务删除级联）。
func SoftDeleteOccurrencesByTasks(ctx context.Context, taskIDs []int) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Where("task_id IN ?", taskIDs).Delete(&Occurrence{}).Error
}

// SkipExpiredOccurrences 按 miss_policy=skip 自动跳过「今天之前」仍未做的实例。
// 当天的逾期实例保留在待办视图中提醒用户。用子查询而非 JOIN UPDATE，兼容 SQLite / PG。
func SkipExpiredOccurrences(ctx context.Context, now time.Time) (int64, error) {
	g, err := db(ctx)
	if err != nil {
		return 0, err
	}
	startOfDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	skipTasks := g.Table("tf_schedules").Select("task_id").
		Where("miss_policy = ? AND is_deleted = 0", MissSkip)
	activeTasks := g.Table("tf_tasks").Select("id").
		Where("status = ? AND archived = ? AND is_deleted = 0", TaskActive, false)
	res := g.Table("tf_occurrences").
		Where("is_deleted = 0 AND status = ? AND scheduled_at < ?", OccScheduled, startOfDay).
		Where("task_id IN (?)", skipTasks).
		Where("task_id IN (?)", activeTasks).
		Updates(map[string]any{"status": OccSkipped, "completed_at": now, "updated_at": now})
	return res.RowsAffected, res.Error
}

// ---------- 待办 / 未来视图 ----------

// OccurrenceFilter 实例视图过滤（零值不过滤）。
type OccurrenceFilter struct {
	Early         bool // 含未来排期
	Upcoming      bool // 仅未来排期
	TaskID        int
	ProjectID     int // 含子项目子树
	Kind          string
	Priority      string
	WorkflowState string
	Title         string
	OverdueOnly   bool
	Sort          string
	Order         string
}

// OccurrenceRow 实例 + 任务 / 项目 / 记忆卡的联表读模型。
type OccurrenceRow struct {
	Occurrence
	TaskTitle        string    
	Kind             string    
	TaskStatus       TaskStatus
	Priority         Priority  
	WorkflowState    string    
	ProjectID        *int      
	ProjectName      string    
	DueAt            *time.Time
	Mastery          *int      
	MetaRaw          string    
	Link             string    
	RawLink          string    
	ContentSize      int       
	FsrsReps         int       
	FsrsLastReviewAt *time.Time
}

// QueryOccurrences 待办 / 未来视图查询。默认只看活跃任务的待做实例；
// 「今日 / 逾期」是查询视图而非存储状态。
func QueryOccurrences(ctx context.Context, now time.Time, f OccurrenceFilter, q pagination.Query) ([]OccurrenceRow, int64, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, 0, err
	}
	base := g.Table("tf_occurrences").
		Joins("JOIN tf_tasks ON tf_tasks.id = tf_occurrences.task_id AND tf_tasks.is_deleted = 0").
		Joins("LEFT JOIN tf_projects ON tf_projects.id = tf_tasks.project_id AND tf_projects.is_deleted = 0").
		Joins("LEFT JOIN tf_cards ON tf_cards.task_id = tf_tasks.id AND tf_cards.is_deleted = 0").
		Where("tf_occurrences.is_deleted = 0").
		Where("tf_occurrences.status IN ?", []OccurrenceStatus{OccScheduled, OccInProgress}).
		Where("tf_tasks.status = ? AND tf_tasks.archived = ?", TaskActive, false)

	if f.Upcoming {
		base = base.Where("tf_occurrences.scheduled_at > ?", now)
	} else if !f.Early {
		base = base.Where("tf_occurrences.scheduled_at <= ?", now)
	}
	if f.TaskID > 0 {
		base = base.Where("tf_occurrences.task_id = ?", f.TaskID)
	}
	if f.ProjectID > 0 {
		ids, err := CollectDescendantProjectIDs(ctx, f.ProjectID)
		if err != nil {
			return nil, 0, err
		}
		base = base.Where("tf_tasks.project_id IN ?", ids)
	}
	if f.Kind != "" {
		base = base.Where("tf_tasks.kind = ?", f.Kind)
	}
	if f.Priority != "" {
		base = base.Where("tf_tasks.priority = ?", f.Priority)
	}
	if f.WorkflowState != "" {
		base = base.Where("tf_tasks.workflow_state = ?", f.WorkflowState)
	}
	if f.Title != "" {
		base = base.Where("tf_tasks.title LIKE ?", "%"+f.Title+"%")
	}
	if f.OverdueOnly {
		base = base.Where("tf_occurrences.deadline IS NOT NULL AND tf_occurrences.deadline < ?", now)
	}

	orderClause := "CASE tf_tasks.priority WHEN 'P0' THEN 9 WHEN 'P1' THEN 7 WHEN 'P3' THEN 3 ELSE 5 END DESC, " +
		"tf_occurrences.deadline ASC NULLS LAST, tf_occurrences.scheduled_at ASC"
	if f.Sort != "" {
		allowed := map[string]string{
			"scheduledAt": "tf_occurrences.scheduled_at",
			"deadline":    "tf_occurrences.deadline",
			"title":       "tf_tasks.title",
			"priority":    "CASE tf_tasks.priority WHEN 'P0' THEN 9 WHEN 'P1' THEN 7 WHEN 'P3' THEN 3 ELSE 5 END",
		}
		if col, ok := allowed[f.Sort]; ok {
			dir := "ASC"
			if f.Order == "desc" {
				dir = "DESC"
			}
			if f.Sort == "deadline" {
				col += " NULLS LAST"
			}
			orderClause = col + " " + dir
		}
	}

	var total int64
	if err := base.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var rows []OccurrenceRow
	if err := base.
		Select("tf_occurrences.*, tf_tasks.title AS task_title, tf_tasks.kind AS kind, tf_tasks.status AS task_status, " +
			"tf_tasks.priority AS priority, tf_tasks.workflow_state AS workflow_state, tf_tasks.project_id AS project_id, " +
			"tf_projects.name AS project_name, tf_tasks.due_at AS due_at, tf_tasks.mastery AS mastery, tf_tasks.meta AS meta_raw, " +
			"tf_tasks.link AS link, tf_tasks.raw_link AS raw_link, tf_tasks.content_size AS content_size, " +
			"tf_cards.reps AS fsrs_reps, tf_cards.last_review_at AS fsrs_last_review_at").
		Order(orderClause).
		Scopes(q.Scope).
		Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

// ---------- 统计读模型 ----------

func DailyCompletionRows(ctx context.Context, cutoff time.Time) ([]time.Time, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct{ CompletedAt time.Time }
	if err := g.Table("tf_occurrences").
		Select("tf_occurrences.completed_at").
		Joins("JOIN tf_tasks ON tf_tasks.id = tf_occurrences.task_id AND tf_tasks.is_deleted = 0").
		Where("tf_occurrences.is_deleted = 0 AND tf_occurrences.status = ? AND tf_occurrences.completed_at >= ?",
			OccDone, cutoff).
		Where("tf_tasks.archived = ?", false).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]time.Time, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.CompletedAt)
	}
	return out, nil
}

// ScheduledRows 区间内每日待办负载（scheduled/in_progress，不含已完成/取消/跳过）。
// 与旧 taskplan activeStats 口径一致：Dashboard「今天到期 / 逾期」由此派生。
func ScheduledRows(ctx context.Context, start, end time.Time) ([]time.Time, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct{ ScheduledAt time.Time }
	if err := g.Table("tf_occurrences").
		Select("tf_occurrences.scheduled_at").
		Joins("JOIN tf_tasks ON tf_tasks.id = tf_occurrences.task_id AND tf_tasks.is_deleted = 0").
		Where("tf_occurrences.is_deleted = 0 AND tf_occurrences.status IN ?",
			[]OccurrenceStatus{OccScheduled, OccInProgress}).
		Where("tf_occurrences.scheduled_at >= ? AND tf_occurrences.scheduled_at < ?", start, end.AddDate(0, 0, 1)).
		Where("tf_tasks.archived = ?", false).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]time.Time, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.ScheduledAt)
	}
	return out, nil
}

type ContributionRow struct {
	TaskID      int
	CompletedAt time.Time
}

func ContributionRows(ctx context.Context, taskIDs []int, start time.Time) ([]ContributionRow, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []ContributionRow
	if err := g.Table("tf_occurrences").
		Select("tf_occurrences.task_id, tf_occurrences.completed_at").
		Where("is_deleted = 0 AND status = ? AND completed_at IS NOT NULL AND completed_at >= ?", OccDone, start).
		Where("task_id IN ?", taskIDs).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// OccurrenceTotals 单任务实例计数（派生统计，不落计数器字段）。
type OccurrenceTotals struct {
	Total      int64
	Completed  int64
	Cancelled  int64
	Skipped    int64
	Pending    int64
}

func TaskOccurrenceTotals(ctx context.Context, taskID int) (OccurrenceTotals, error) {
	g, err := db(ctx)
	if err != nil {
		return OccurrenceTotals{}, err
	}
	var out OccurrenceTotals
	count := func(statuses ...OccurrenceStatus) (int64, error) {
		var c int64
		q := g.Model(&Occurrence{}).Where("task_id = ?", taskID)
		if len(statuses) > 0 {
			q = q.Where("status IN ?", statuses)
		}
		err := q.Count(&c).Error
		return c, err
	}
	if out.Total, err = count(); err != nil {
		return out, err
	}
	if out.Completed, err = count(OccDone); err != nil {
		return out, err
	}
	if out.Cancelled, err = count(OccCancelled); err != nil {
		return out, err
	}
	if out.Skipped, err = count(OccSkipped); err != nil {
		return out, err
	}
	if out.Pending, err = count(OccScheduled, OccInProgress); err != nil {
		return out, err
	}
	return out, nil
}

// DoneDatesDesc 最近完成日期（降序、去重前的原始行），streak 派生用。
func DoneDatesDesc(ctx context.Context, taskID int, limit int) ([]time.Time, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []struct{ CompletedAt time.Time }
	if err := g.Model(&Occurrence{}).
		Select("completed_at").
		Where("task_id = ? AND status = ? AND completed_at IS NOT NULL", taskID, OccDone).
		Order("completed_at DESC").Limit(limit).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]time.Time, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.CompletedAt)
	}
	return out, nil
}