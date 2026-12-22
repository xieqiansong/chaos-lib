package datacache

import (
	"errors"

	"chaos-go/internal/framework/config"
	"gorm.io/gorm"
)

var ErrDBUnavailable = errors.New("datacache: database unavailable")

func db() (*gorm.DB, error) {
	g, err := config.DB()
	if err != nil {
		return nil, ErrDBUnavailable
	}
	return g, nil
}

func CreateCache(row *DataCache) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Create(row).Error
}

func FindLatest(category, key string) (*DataCache, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	var row DataCache
	err = g.
		Where("category = ? AND key = ?", category, key).
		Order("id DESC").
		First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}
