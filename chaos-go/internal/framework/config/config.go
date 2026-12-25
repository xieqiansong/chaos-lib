package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var dbInstance *gorm.DB

// ErrDBUnavailable 表示数据库尚未初始化或连接失败。
var ErrDBUnavailable = errors.New("database unavailable")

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
		// 把 PRAGMA 注入 DSN，每个新连接建立时自动执行（所有 MaxOpenConns 产生的连接都生效）
		dialector = sqlite.Open(buildSQLiteDSN(dsn, sqlitePragmas()))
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
		// WAL 下支持多读 + 单写，2 个连接足够；DELETE 模式下单写者也只需要 2
		sqlDB.SetMaxOpenConns(2)
		sqlDB.SetMaxIdleConns(2)
	} else {
		sqlDB.SetMaxOpenConns(32)
		sqlDB.SetMaxIdleConns(8)
		sqlDB.SetConnMaxLifetime(time.Hour)
	}

	return db, nil
}

// sqlitePragmas 返回要施加到所有 SQLite 连接的 PRAGMA 列表。
// 通过 DSN _pragma= 参数注入（而非 sqlDB.Exec），确保 MaxOpenConns 产生的每个新连接都自动执行。
func sqlitePragmas() []string {
	return []string{
		"journal_mode=WAL",   // WAL 支持多读 + 单写，比 DELETE 模式锁冲突少得多（daemon 已是独立进程，无 fork 问题）
		"synchronous=NORMAL", // WAL 下 NORMAL 足够安全，写性能更好
		"busy_timeout=10000", // 锁冲突时等待 10 秒再返回 SQLITE_BUSY
		"temp_store=MEMORY",  // 临时表放内存，避免受限环境临时目录问题
		"foreign_keys=ON",    // 启用外键约束
	}
}

// buildSQLiteDSN 在原始 DSN 上追加 _pragma 参数，每个 PRAGMA 对应一个 _pragma=key(value) 查询参数。
// glebarez/sqlite 驱动识别此格式，连接建立时逐条执行。
func buildSQLiteDSN(path string, pragmas []string) string {
	if len(pragmas) == 0 {
		return path
	}
	sep := "?"
	if strings.ContainsRune(path, '?') {
		sep = "&"
	}
	var b strings.Builder
	b.WriteString(path)
	b.WriteString(sep)
	for i, p := range pragmas {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString("_pragma=")
		b.WriteString(url.QueryEscape(p))
	}
	return b.String()
}

// AutoMigrate 逐个模型迁移：单个模型失败不影响其余模型，错误聚合后一并返回。
// gorm 的 AutoMigrate 在首个错误处即整体中止；曾因 proxy.BrowserHistory 的 url btree 索引
// 在 PostgreSQL 上建索引失败（存量超长数据，SQLSTATE 54000），导致排在后面的模型全部无法建表。
func AutoMigrate(db *gorm.DB, dst ...interface{}) error {
	var errs []error
	for _, m := range dst {
		if err := db.AutoMigrate(m); err != nil {
			errs = append(errs, fmt.Errorf("%T: %w", m, err))
		}
	}
	return errors.Join(errs...)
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

// DB 返回已就绪的数据库实例；未就绪时返回 ErrDBUnavailable，避免各模块重复判空。
func DB() (*gorm.DB, error) {
	g := GetDB()
	if g == nil {
		return nil, ErrDBUnavailable
	}
	return g, nil
}

// SetDB 注入数据库实例（测试或组合根使用），返回替换前的实例，便于 cleanup 恢复。
func SetDB(db *gorm.DB) *gorm.DB {
	prev := dbInstance
	dbInstance = db
	return prev
}
