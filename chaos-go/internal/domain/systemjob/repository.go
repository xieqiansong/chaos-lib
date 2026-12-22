package systemjob

import (
	"context"
	"time"

	"chaos-go/internal/framework/config"
	"gorm.io/gorm"
)

func db() (*gorm.DB, error) {
	return config.DB()
}

// purgeExpired 删除指定表中时间列早于 cutoff 的记录。
// 与原行为保持一致：数据库不可用时静默跳过（返回 0, nil）。
func purgeExpired(ctx context.Context, table, timeCol string, cutoff time.Time) (int64, error) {
	g, err := db()
	if err != nil {
		return 0, nil
	}
	result := g.WithContext(ctx).Table(table).Where(timeCol+" < ?", cutoff).Delete(nil)
	return result.RowsAffected, result.Error
}
