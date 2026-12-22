package taskplan

import (
	"errors"

	"chaos-go/internal/framework/config"
	"gorm.io/gorm"
)

var ErrDBUnavailable = errors.New("taskplan: database unavailable")

func db() (*gorm.DB, error) {
	g, err := config.DB()
	if err != nil {
		return nil, ErrDBUnavailable
	}
	return g, nil
}

func CollectDescendantPlanIDs(rootID int) ([]int, error) {
	g, err := db()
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

func FindActiveTaskPlan(id int) (*TaskPlan, error) {
	g, err := db()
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

func GetTaskPlanByID(id int) (*TaskPlan, error) {
	g, err := db()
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

func CreateTaskPlanRow(plan *TaskPlan) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Create(plan).Error
}

func UpdateTaskPlanColumns(id int, updates map[string]interface{}) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Model(&TaskPlan{}).Where("id = ?", id).Updates(updates).Error
}

func SaveTaskPlan(plan *TaskPlan) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Save(plan).Error
}

func CountChildPlans(id int) (int64, error) {
	g, err := db()
	if err != nil {
		return 0, err
	}
	var c int64
	if err := g.Model(&TaskPlan{}).Where("parent_id = ?", id).Count(&c).Error; err != nil {
		return 0, err
	}
	return c, nil
}

func CountActiveTasks(planID int) (int64, error) {
	g, err := db()
	if err != nil {
		return 0, err
	}
	var c int64
	if err := g.Model(&Task{}).Where("plan_id = ? AND status = ?", planID, TaskStatusActive).Count(&c).Error; err != nil {
		return 0, err
	}
	return c, nil
}

func UpdatePlanColumnsByIDs(ids []int, updates map[string]interface{}) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Model(&TaskPlan{}).Where("id IN ?", ids).Updates(updates).Error
}

func ListPlans(planType, status string) ([]TaskPlan, error) {
	g, err := db()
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
	var plans []TaskPlan
	if err := q.Order("order_num ASC, priority DESC, created_at DESC, id DESC").Find(&plans).Error; err != nil {
		return nil, err
	}
	return plans, nil
}

func ListPlanTreeRows() ([]TaskPlan, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	var plans []TaskPlan
	if err := g.Select("ID", "ParentID", "Name", "Status", "PlanType", "TaskCount", "Priority", "OrderNum", "Link", "IsSuspended", "FsrsReps").
		Find(&plans).Error; err != nil {
		return nil, err
	}
	return plans, nil
}
