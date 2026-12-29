package taskplan

import (
	"context"
	"errors"
	"time"

	"chaos-go/internal/framework/config"
	"gorm.io/gorm"
)

var ErrDBUnavailable = errors.New("taskplan: database unavailable")

func db(ctx context.Context) (*gorm.DB, error) {
	g, err := config.DB()
	if err != nil {
		return nil, ErrDBUnavailable
	}
	return g.WithContext(ctx), nil
}

func CollectDescendantPlanIDs(ctx context.Context, rootID int) ([]int, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	ids := []int{}
	var walk func(int) error
	walk = func(id int) error {
		ids = append(ids, id)
		var children []TaskPlan
		if err := g.Where("parent_id = ?", id).Find(&children).Error; err != nil {
			return err
		}
		for _, child := range children {
			if err := walk(child.ID); err != nil {
				return err
			}
		}
		return nil
	}
	return ids, walk(rootID)
}

func FindActiveTaskPlan(ctx context.Context, id int) (*TaskPlan, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var plan TaskPlan
	if err := g.Where("id = ?", id).First(&plan).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPlanNotFound
		}
		return nil, err
	}
	return &plan, nil
}

func GetTaskPlanByID(ctx context.Context, id int) (*TaskPlan, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var plan TaskPlan
	if err := g.First(&plan, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPlanNotFound
		}
		return nil, err
	}
	return &plan, nil
}

func CreateTaskPlanRow(ctx context.Context, plan *TaskPlan) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Create(plan).Error
}

func UpdateTaskPlanColumns(ctx context.Context, id int, updates map[string]interface{}) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Model(&TaskPlan{}).Where("id = ?", id).Updates(updates).Error
}

func SaveTaskPlan(ctx context.Context, plan *TaskPlan) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Save(plan).Error
}

func CountChildPlans(ctx context.Context, id int) (int64, error) {
	g, err := db(ctx)
	if err != nil {
		return 0, err
	}
	var c int64
	if err := g.Model(&TaskPlan{}).Where("parent_id = ?", id).Count(&c).Error; err != nil {
		return 0, err
	}
	return c, nil
}

func CountActiveTasks(ctx context.Context, planID int) (int64, error) {
	g, err := db(ctx)
	if err != nil {
		return 0, err
	}
	var c int64
	if err := g.Model(&Task{}).Where("plan_id = ? AND status = ?", planID, TaskStatusActive).Count(&c).Error; err != nil {
		return 0, err
	}
	return c, nil
}

func UpdatePlanColumnsByIDs(ctx context.Context, ids []int, updates map[string]interface{}) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Model(&TaskPlan{}).Where("id IN ?", ids).Updates(updates).Error
}

func ListPlans(ctx context.Context, planType, status string) ([]TaskPlan, error) {
	return ListPlansByDomain(ctx, planType, status, "")
}

func ListPlansByDomain(ctx context.Context, planType, status, domain string) ([]TaskPlan, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	q := g.Model(&TaskPlan{})
	if planType != "" {
		q = q.Where("plan_type = ?", planType)
	}
	if status != "" {
		q = q.Where("status = ?", status)
	}
	if domain != "" {
		q = q.Where("domain = ?", domain)
	}
	var plans []TaskPlan
	if err := q.Order("order_num ASC, priority DESC, created_at DESC, id DESC").Find(&plans).Error; err != nil {
		return nil, err
	}
	return plans, nil
}

func ListPlanTreeRows(ctx context.Context) ([]TaskPlan, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var plans []TaskPlan
	if err := g.Select("ID", "ParentID", "Name", "Status", "PlanType", "TaskCount", "Priority", "OrderNum", "Link", "IsSuspended", "FsrsReps",
		"Domain", "WorkflowState", "PriorityLevel", "DueAt", "Mastery", "Meta").
		Find(&plans).Error; err != nil {
		return nil, err
	}
	return plans, nil
}

// UpdateActiveTasksDeadlineForPlan 让计划下活跃任务的截止时间跟随计划期望完成时间。
func UpdateActiveTasksDeadlineForPlan(ctx context.Context, planID int, deadline, now time.Time) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Model(&Task{}).
		Where("plan_id = ? AND status = ?", planID, TaskStatusActive).
		Updates(map[string]interface{}{"deadline": deadline, "updated_at": now}).Error
}
