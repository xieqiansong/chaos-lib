package svcregistry

import (
	"errors"

	"chaos-go/internal/framework/config"
	"gorm.io/gorm"
)

func isNotFound(err error) bool {
	return errors.Is(err, gorm.ErrRecordNotFound)
}

func FindByID(id int) (*ServiceRegistry, error) {
	db := config.GetDB()
	if db == nil {
		return nil, ErrDBUnavailable
	}
	var row ServiceRegistry
	if err := db.First(&row, "id = ?", id).Error; err != nil {
		if isNotFound(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &row, nil
}

func FindByKey(key string) (*ServiceRegistry, error) {
	db := config.GetDB()
	if db == nil {
		return nil, ErrDBUnavailable
	}
	var row ServiceRegistry
	if err := db.First(&row, "service_key = ?", key).Error; err != nil {
		if isNotFound(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &row, nil
}

func FindAll() ([]ServiceRegistry, error) {
	db := config.GetDB()
	if db == nil {
		return nil, ErrDBUnavailable
	}
	var rows []ServiceRegistry
	if err := db.Order("provider_node ASC, unified_port ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func FindActive() ([]ServiceRegistry, error) {
	db := config.GetDB()
	if db == nil {
		return nil, ErrDBUnavailable
	}
	var rows []ServiceRegistry
	if err := db.Where("status = ?", 1).
		Order("provider_node ASC, unified_port ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func FindByProviderNode(node string) ([]ServiceRegistry, error) {
	db := config.GetDB()
	if db == nil {
		return nil, ErrDBUnavailable
	}
	var rows []ServiceRegistry
	if err := db.Where("provider_node = ? AND status = ?", node, 1).
		Order("unified_port ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func Save(row *ServiceRegistry) error {
	db := config.GetDB()
	if db == nil {
		return ErrDBUnavailable
	}
	return db.Save(row).Error
}

func KeyExists(key string, excludeID int) (bool, error) {
	db := config.GetDB()
	if db == nil {
		return false, ErrDBUnavailable
	}
	var count int64
	q := db.Model(&ServiceRegistry{}).Where("service_key = ?", key)
	if excludeID > 0 {
		q = q.Where("id != ?", excludeID)
	}
	if err := q.Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

// PurgeDeletedByKey 物理清除指定 service_key 的软删除记录。
// service_key 带唯一索引，软删除行仍占用键值，同名重建或改名会命中唯一约束；
// 复用同一标识时用新记录覆盖回收站里的旧记录，避免冲突。
func PurgeDeletedByKey(key string, excludeID int) error {
	db := config.GetDB()
	if db == nil {
		return ErrDBUnavailable
	}
	q := db.Unscoped().Where("service_key = ? AND is_deleted = 1", key)
	if excludeID > 0 {
		q = q.Where("id != ?", excludeID)
	}
	return q.Delete(&ServiceRegistry{}).Error
}
