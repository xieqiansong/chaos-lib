// Package testutil 提供测试用的基础设施（内存 SQLite、DB 注入与清理）。
package testutil

import (
	"testing"

	"chaos-go/internal/framework/config"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// NewTestDB 创建一份独立的内存 SQLite，注入 config 并在测试结束时恢复原实例。
// models 非空时自动迁移；单连接可避免 :memory: 在连接池下出现多份库。
func NewTestDB(t *testing.T, models ...any) *gorm.DB {
	t.Helper()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("testutil: 打开内存 SQLite 失败: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("testutil: 获取 sql.DB 失败: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)

	if len(models) > 0 {
		if err := db.AutoMigrate(models...); err != nil {
			_ = sqlDB.Close()
			t.Fatalf("testutil: 自动迁移失败: %v", err)
		}
	}

	prev := config.SetDB(db)
	t.Cleanup(func() {
		config.SetDB(prev)
		_ = sqlDB.Close()
	})
	return db
}
