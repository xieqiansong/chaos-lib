package dict

import (
	"errors"

	"chaos-go/internal/framework/config"
	"gorm.io/gorm"
)

var (
	ErrDBUnavailable    = errors.New("dict: database unavailable")
	ErrDictTypeNotFound = errors.New("dict: 字典类型不存在")
	ErrDictDataNotFound = errors.New("dict: 字典数据不存在")
)

func db() (*gorm.DB, error) {
	g, err := config.DB()
	if err != nil {
		return nil, ErrDBUnavailable
	}
	return g, nil
}

func FindDictTypeByID(id int) (*DictType, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	var row DictType
	if err := g.First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrDictTypeNotFound
		}
		return nil, err
	}
	return &row, nil
}

func UpdateDictTypeStatus(id int, status bool) (*DictType, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	if err := g.Model(&DictType{}).Where("id = ?", id).Update("status", status).Error; err != nil {
		return nil, err
	}
	var row DictType
	if err := g.First(&row, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func FindDictDataByID(id int) (*DictData, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	var row DictData
	if err := g.First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrDictDataNotFound
		}
		return nil, err
	}
	return &row, nil
}

func UpdateDictDataStatus(id int, status bool) (*DictData, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	if err := g.Model(&DictData{}).Where("id = ?", id).Update("status", status).Error; err != nil {
		return nil, err
	}
	var row DictData
	if err := g.First(&row, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func ListByTypeCode(code string) ([]DictData, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	var rows []DictData
	if err := g.Where("type_code = ?", code).Order("sort ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func ListEnabledByTypeCode(code string) ([]DictData, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	var rows []DictData
	if err := g.Where("type_code = ? AND status = ?", code, true).Order("sort ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}
