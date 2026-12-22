package project

import (
	"errors"
	"time"

	"chaos-go/internal/framework/config"
	"gorm.io/gorm"
)

func db() (*gorm.DB, error) {
	g, err := config.DB()
	if err != nil {
		return nil, ErrDBUnavailable
	}
	return g, nil
}

func FindGroupByID(id int) (*ProjectGroup, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	var group ProjectGroup
	if err := g.Where("id = ?", id).First(&group).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrGroupNotFound
		}
		return nil, err
	}
	return &group, nil
}

func FindProjectByID(id int) (*Project, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	var p Project
	if err := g.Where("id = ?", id).First(&p).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrProjectNotFound
		}
		return nil, err
	}
	return &p, nil
}

func DeleteProjectsByGroup(groupID int) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Model(&Project{}).
		Where("group_id = ?", groupID).
		Updates(map[string]any{"is_deleted": 1, "updated_at": time.Now()}).Error
}

func FindActiveProjectsByGroup(groupID int) ([]Project, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	var children []Project
	if err := g.Where("group_id = ?", groupID).Find(&children).Error; err != nil {
		return nil, err
	}
	return children, nil
}

func UpdateProjectAbsolutePath(id int, newAbs string) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Model(&Project{}).
		Where("id = ?", id).
		Updates(map[string]any{"absolute_path": newAbs, "updated_at": time.Now()}).Error
}

func ListActiveProjects(groupID *int, name string) ([]Project, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	q := g.Model(&Project{})
	if groupID != nil {
		q = q.Where("group_id = ?", *groupID)
	}
	if name != "" {
		q = q.Where("name LIKE ?", "%"+name+"%")
	}
	var projects []Project
	if err := q.Order("last_accessed_at DESC NULLS LAST, created_at DESC, id DESC").Find(&projects).Error; err != nil {
		return nil, err
	}
	return projects, nil
}

func UpdateProjectLocation(id, groupID int, newAbs, newRel string) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Model(&Project{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"group_id":      groupID,
			"absolute_path": newAbs,
			"relative_path": newRel,
			"updated_at":    time.Now(),
		}).Error
}

func TouchProjectAccess(id int) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Model(&Project{}).
		Where("id = ?", id).
		Updates(map[string]any{"last_accessed_at": time.Now(), "updated_at": time.Now()}).Error
}
