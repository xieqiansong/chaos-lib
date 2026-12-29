package taskflow

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"chaos-go/internal/framework/config"
	"gorm.io/gorm"
)

func db(ctx context.Context) (*gorm.DB, error) {
	g, err := config.DB()
	if err != nil {
		return nil, ErrDBUnavailable
	}
	return g.WithContext(ctx), nil
}

// ---------- 项目 ----------

func FindProject(ctx context.Context, id int) (*Project, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var p Project
	if err := g.First(&p, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrProjectNotFound
		}
		return nil, err
	}
	return &p, nil
}

func ListProjects(ctx context.Context) ([]Project, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []Project
	if err := g.Order("order_num ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func CreateProjectRow(ctx context.Context, p *Project) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Create(p).Error
}

func SaveProject(ctx context.Context, p *Project) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Save(p).Error
}

func CountChildProjects(ctx context.Context, id int) (int64, error) {
	g, err := db(ctx)
	if err != nil {
		return 0, err
	}
	var c int64
	err = g.Model(&Project{}).Where("parent_id = ?", id).Count(&c).Error
	return c, err
}

func CountTasksInProject(ctx context.Context, projectID int) (int64, error) {
	g, err := db(ctx)
	if err != nil {
		return 0, err
	}
	var c int64
	err = g.Model(&Task{}).Where("project_id = ?", projectID).Count(&c).Error
	return c, err
}

func CollectDescendantProjectIDs(ctx context.Context, rootID int) ([]int, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	ids := []int{}
	var walk func(int) error
	walk = func(id int) error {
		ids = append(ids, id)
		var children []Project
		if err := g.Where("parent_id = ?", id).Find(&children).Error; err != nil {
			return err
		}
		for _, c := range children {
			if err := walk(c.ID); err != nil {
				return err
			}
		}
		return nil
	}
	return ids, walk(rootID)
}

// ---------- 任务 ----------

func FindTask(ctx context.Context, id int) (*Task, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var t Task
	if err := g.First(&t, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTaskNotFound
		}
		return nil, err
	}
	return &t, nil
}

func FindTaskByLegacyRef(ctx context.Context, ref string) (*Task, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var t Task
	if err := g.First(&t, "legacy_ref = ?", ref).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &t, nil
}

func FindProjectByLegacyRef(ctx context.Context, ref string) (*Project, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var p Project
	if err := g.First(&p, "legacy_ref = ?", ref).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

// TaskFilter 任务列表过滤（零值不过滤）。
type TaskFilter struct {
	ProjectID     int // 含子项目子树
	ParentID      *int
	TopLevelOnly  bool // parent_id IS NULL
	Kind          string
	Status        string
	WorkflowState string
	Priority      string
	Title         string
	Archived      *bool
}

func ListTasks(ctx context.Context, f TaskFilter) ([]Task, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	q := g.Model(&Task{})
	if f.ProjectID > 0 {
		ids, err := CollectDescendantProjectIDs(ctx, f.ProjectID)
		if err != nil {
			return nil, err
		}
		q = q.Where("project_id IN ?", ids)
	}
	if f.ParentID != nil {
		q = q.Where("parent_id = ?", *f.ParentID)
	}
	if f.TopLevelOnly {
		q = q.Where("parent_id IS NULL")
	}
	if f.Kind != "" {
		q = q.Where("kind = ?", f.Kind)
	}
	if f.Status != "" {
		q = q.Where("status = ?", f.Status)
	}
	if f.WorkflowState != "" {
		q = q.Where("workflow_state = ?", f.WorkflowState)
	}
	if f.Priority != "" {
		q = q.Where("priority = ?", f.Priority)
	}
	if f.Title != "" {
		q = q.Where("title LIKE ?", "%"+f.Title+"%")
	}
	if f.Archived != nil {
		q = q.Where("archived = ?", *f.Archived)
	}
	var rows []Task
	if err := q.Order("order_num ASC, id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func CreateTaskRow(ctx context.Context, t *Task) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Create(t).Error
}

func SaveTask(ctx context.Context, t *Task) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Save(t).Error
}

func UpdateTaskColumns(ctx context.Context, id int, updates map[string]any) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Model(&Task{}).Where("id = ?", id).Updates(updates).Error
}

func CountChildTasks(ctx context.Context, id int) (int64, error) {
	g, err := db(ctx)
	if err != nil {
		return 0, err
	}
	var c int64
	err = g.Model(&Task{}).Where("parent_id = ?", id).Count(&c).Error
	return c, err
}

func CollectDescendantTaskIDs(ctx context.Context, rootID int) ([]int, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	ids := []int{}
	var walk func(int) error
	walk = func(id int) error {
		ids = append(ids, id)
		var children []Task
		if err := g.Where("parent_id = ?", id).Find(&children).Error; err != nil {
			return err
		}
		for _, c := range children {
			if err := walk(c.ID); err != nil {
				return err
			}
		}
		return nil
	}
	return ids, walk(rootID)
}

// ListActiveScheduledTasks 巡检入口：活跃、未归档、带排期的任务。
func ListActiveScheduledTasks(ctx context.Context) ([]Task, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []Task
	if err := g.Where("status = ? AND archived = ?", TaskActive, false).
		Order("id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// ---------- 排期 ----------

func FindScheduleByTask(ctx context.Context, taskID int) (*Schedule, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var s Schedule
	if err := g.First(&s, "task_id = ?", taskID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

func CreateSchedule(ctx context.Context, s *Schedule) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Create(s).Error
}

func SaveSchedule(ctx context.Context, s *Schedule) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Save(s).Error
}

// ListSchedulesByTasks 批量取排期（列表视图用，避免 N+1）。
func ListSchedulesByTasks(ctx context.Context, taskIDs []int) (map[int]*Schedule, error) {
	out := map[int]*Schedule{}
	if len(taskIDs) == 0 {
		return out, nil
	}
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rows []Schedule
	if err := g.Where("task_id IN ?", taskIDs).Find(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		out[rows[i].TaskID] = &rows[i]
	}
	return out, nil
}

// SoftDeleteSchedulesByTasks / SoftDeleteCardsByTasks / SoftDeleteTasksByIDs 任务删除级联。
func SoftDeleteSchedulesByTasks(ctx context.Context, taskIDs []int) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Where("task_id IN ?", taskIDs).Delete(&Schedule{}).Error
}

func SoftDeleteCardsByTasks(ctx context.Context, taskIDs []int) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Where("task_id IN ?", taskIDs).Delete(&Card{}).Error
}

func SoftDeleteTasksByIDs(ctx context.Context, taskIDs []int) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Where("id IN ?", taskIDs).Delete(&Task{}).Error
}

// ---------- 记忆卡 ----------

func FindCardByTask(ctx context.Context, taskID int) (*Card, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var c Card
	if err := g.First(&c, "task_id = ?", taskID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

func SaveCard(ctx context.Context, c *Card) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Save(c).Error
}

// ---------- 事件 ----------

// AddEvent 追加活动日志；payload 序列化为 JSON。写失败只返回错误，由调用方决定是否阻断。
func AddEvent(ctx context.Context, taskID int, occurrenceID *int, eventType string, payload any, actor string) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	raw := ""
	if payload != nil {
		if b, err := json.Marshal(payload); err == nil {
			raw = string(b)
		}
	}
	return g.Create(&Event{
		TaskID:       taskID,
		OccurrenceID: occurrenceID,
		Type:         eventType,
		Payload:      raw,
		Actor:        actor,
		CreatedAt:    time.Now(),
	}).Error
}

func ListEvents(ctx context.Context, taskID int, limit int) ([]Event, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	var rows []Event
	if err := g.Where("task_id = ?", taskID).Order("id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}