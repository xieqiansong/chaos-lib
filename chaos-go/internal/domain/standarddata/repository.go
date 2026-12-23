package standarddata

import (
	"context"
	"errors"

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

func FindActiveByID(ctx context.Context, id string) (*StandardData, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var row StandardData
	if err := g.First(&row, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRecordNotFound
		}
		return nil, err
	}
	return &row, nil
}

func SetStatus(ctx context.Context, id string, status bool) (*StandardData, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	if err := g.Model(&StandardData{}).
		Where("id = ?", id).
		Update("enabled", status).Error; err != nil {
		return nil, err
	}
	var row StandardData
	if err := g.First(&row, "id = ?", id).Error; err != nil {
		return nil, err
	}
	return &row, nil
}
