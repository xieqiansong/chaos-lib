package sysconfig

import (
	"chaos-go/internal/framework/config"
)

// ListBySection 返回某 section 下的全部配置，按 config_key 排序。
func ListBySection(section string) ([]*SysConfig, error) {
	db := config.GetDB()
	if db == nil {
		return nil, errDBUnavailable
	}
	var rows []*SysConfig
	if err := db.Where("section = ?", section).Order("config_key ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// ListSections 返回所有不重复的 section 名。
func ListSections() ([]string, error) {
	db := config.GetDB()
	if db == nil {
		return nil, errDBUnavailable
	}
	var sections []string
	if err := db.Model(&SysConfig{}).Distinct("section").Order("section ASC").Pluck("section", &sections).Error; err != nil {
		return nil, err
	}
	return sections, nil
}

// FindByKey 精确查找一条记录（section + config_key 联合唯一）。
func FindByKey(section, key string) (*SysConfig, error) {
	db := config.GetDB()
	if db == nil {
		return nil, errDBUnavailable
	}
	var row SysConfig
	if err := db.Where("section = ? AND config_key = ?", section, key).First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// Upsert 按 section + config_key 做 insert-or-update。
// 传入 id>0 时直接按 id 更新（不检查 section/key），否则按联合唯一键 upsert。
func Upsert(row *SysConfig) (*SysConfig, error) {
	db := config.GetDB()
	if db == nil {
		return nil, errDBUnavailable
	}

	if row.ID > 0 {
		if err := db.Save(row).Error; err != nil {
			return nil, err
		}
		return row, nil
	}

	var existing SysConfig
	tx := db.Begin()
	if err := tx.Where("section = ? AND config_key = ?", row.Section, row.ConfigKey).First(&existing).Error; err == nil {
		row.ID = existing.ID
		if err := tx.Save(row).Error; err != nil {
			tx.Rollback()
			return nil, err
		}
	} else {
		if err := tx.Create(row).Error; err != nil {
			tx.Rollback()
			return nil, err
		}
	}
	if err := tx.Commit().Error; err != nil {
		return nil, err
	}
	return row, nil
}
