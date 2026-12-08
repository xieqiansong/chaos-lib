package config

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var dbInstance *gorm.DB

func privateConnectDB() (*gorm.DB, error) {
	cfg := GetConfig()
	dsn := cfg.Database.GetDSN()

	var dialector gorm.Dialector
	switch cfg.Database.Type {
	case "sqlite":

		if dir := filepath.Dir(dsn); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0755); err != nil {
				return nil, fmt.Errorf("failed to create sqlite dir: %v", err)
			}
		}
		dialector = sqlite.Open(dsn)
	default:
		dialector = postgres.Open(dsn)
	}

	db, err := gorm.Open(dialector, &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect database: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get sql.DB from GORM: %v", err)
	}

	if cfg.Database.Type == "sqlite" {

		sqlDB.SetMaxOpenConns(2) // WAL 下单连接写 + 第二连接读/兜底，避免 HTTP handler 被后台任务长持锁
		sqlDB.SetMaxIdleConns(2)

		// journal_mode：Windows 保持 DELETE（pm2/fork 场景 WAL 临时文件锁不稳），
		// 其余 OS（Linux / macOS / Termux Android）启用 WAL，读写并发、持锁更短
		journalMode := "DELETE"
		synchronous := "FULL"
		if runtime.GOOS != "windows" {
			journalMode = "WAL"
			synchronous = "NORMAL" // WAL 下 NORMAL 已足够安全，写性能更好
		}
		if _, err := sqlDB.Exec(fmt.Sprintf("PRAGMA journal_mode=%s", journalMode)); err != nil {
			slog.Warn("设置 SQLite journal_mode 失败", "mode", journalMode, "err", err)
		}
		if _, err := sqlDB.Exec(fmt.Sprintf("PRAGMA synchronous=%s", synchronous)); err != nil {
			slog.Warn("设置 SQLite synchronous 失败", "mode", synchronous, "err", err)
		}
		// busy_timeout：锁冲突时等待 5 秒再返回 SQLITE_BUSY，避免 Termux/慢 IO 下瞬时锁导致请求卡死
		if _, err := sqlDB.Exec("PRAGMA busy_timeout=5000"); err != nil {
			slog.Warn("设置 SQLite busy_timeout 失败", "err", err)
		}
		// 临时表放内存，避免在受限环境下打开临时目录失败
		if _, err := sqlDB.Exec("PRAGMA temp_store=MEMORY"); err != nil {
			slog.Warn("设置 SQLite temp_store 失败", "err", err)
		}
		if _, err := sqlDB.Exec("PRAGMA foreign_keys=ON"); err != nil {
			slog.Warn("开启 SQLite 外键失败", "err", err)
		}
	} else {
		sqlDB.SetMaxOpenConns(32)
		sqlDB.SetMaxIdleConns(8)
		sqlDB.SetConnMaxLifetime(time.Hour)
	}

	return db, nil
}

func AutoMigrate(db *gorm.DB, dst ...interface{}) error {
	return db.AutoMigrate(dst...)
}

func GetDB() *gorm.DB {
	if dbInstance == nil {
		db, err := privateConnectDB()
		if err != nil {
			slog.Error("数据库连接失败", "err", err)
			return nil
		}
		dbInstance = db
		slog.Info("Connected to database with GORM")
	}
	return dbInstance
}
