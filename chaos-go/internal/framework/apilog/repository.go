package apilog

import (
	"chaos-go/internal/framework/config"
	"gorm.io/gorm"
)

func db() (*gorm.DB, error) {
	return config.DB()
}

func insertLogs(batch []*ApiLog) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Create(batch).Error
}
