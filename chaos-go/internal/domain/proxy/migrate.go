package proxy

import (
	"log/slog"

	"gorm.io/gorm"
)

// Migrate 在 AutoMigrate 之后按方言补建 browser_histories.url 索引。
// 频繁访问/书签接口按 url 等值 JOIN 两表，无索引时 SQLite 全表扫描叠加 WAL 写竞争曾导致接口 26s+ 超时。
// url 列存量数据存在超长值（>2704 字节），PostgreSQL 的 btree 索引创建会失败（SQLSTATE 54000），
// 因此模型上不声明 index，改在此处建：SQLite 用普通索引，PostgreSQL 用 hash 索引（无行长限制，等值 JOIN 同样可命中）。
func Migrate(db *gorm.DB) error {
	dialect := db.Dialector.Name()
	stmt := "CREATE INDEX IF NOT EXISTS idx_browser_histories_url ON browser_histories(url)"
	if dialect == "postgres" {
		stmt = "CREATE INDEX IF NOT EXISTS idx_browser_histories_url ON browser_histories USING hash (url)"
	}
	if err := db.Exec(stmt).Error; err != nil {
		return err
	}
	slog.Info("browser_histories.url 索引就绪", "dialect", dialect)
	return nil
}
