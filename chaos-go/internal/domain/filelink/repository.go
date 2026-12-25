package filelink

import (
	"context"
	"errors"
	"strings"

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

func createLink(ctx context.Context, l *FileLink) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Create(l).Error
}

// hasPathConflict 检查新链接路径或新数据路径是否已出现在现有记录中，避免重复登记形成环。
func hasPathConflict(ctx context.Context, origin, destination string) (bool, error) {
	g, err := db(ctx)
	if err != nil {
		return false, err
	}
	o, d := strings.ToLower(origin), strings.ToLower(destination)
	var count int64
	err = g.Model(&FileLink{}).
		Where("LOWER(source_path) IN ? OR LOWER(target_path) IN ?", []string{o, d}, []string{o, d}).
		Count(&count).Error
	return count > 0, err
}
