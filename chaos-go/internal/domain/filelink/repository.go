package filelink

import (
	"context"
	"errors"

	"chaos-go/internal/framework/config"
	"gorm.io/gorm"
)

var (
	ErrDBUnavailable = errors.New("filelink: database unavailable")
	ErrLinkNotFound  = errors.New("filelink: 文件连接不存在")
)

func db(ctx context.Context) (*gorm.DB, error) {
	g, err := config.DB()
	if err != nil {
		return nil, ErrDBUnavailable
	}
	return g.WithContext(ctx), nil
}

func findByID(ctx context.Context, id int) (*FileLink, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var link FileLink
	if err := g.First(&link, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrLinkNotFound
		}
		return nil, err
	}
	return &link, nil
}

func updateStatus(ctx context.Context, id int, status bool) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Model(&FileLink{}).Where("id = ?", id).Update("status", status).Error
}
