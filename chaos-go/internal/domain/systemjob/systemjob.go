package systemjob

import (
	"context"
	"log/slog"
	"time"

	"chaos-go/internal/domain/portfwd"
	"chaos-go/internal/domain/taskplan"
	"chaos-go/internal/framework/config"
	renv "chaos-go/internal/framework/resp"
	"chaos-go/internal/platform/stunpf"
	"chaos-go/internal/platform/stunsync"

	"chaos-go/internal/framework/web"
)

const retentionDays = 15

func RegisterV1(rg *web.RouterGroup) {
	g := rg.Group("/system-jobs")
	g.POST("/sweep", func(c *web.Context) {
		taskplan.SweepScheduledTaskPlans()
		renv.Success(c, nil)
	})
	g.POST("/portForwardSelfHeal", func(c *web.Context) {
		portfwd.SelfHealForwards(nil)
		renv.Success(c, nil)
	})
	g.POST("/stunRuleSync", func(c *web.Context) {
		stunsync.RunSync()
		renv.Success(c, nil)
	})
	g.POST("/stunPortForwardSync", func(c *web.Context) {
		stunpf.RunSync()
		renv.Success(c, nil)
	})
	g.POST("/purgeLogs", func(c *web.Context) {
		PurgeOldRecords(context.Background())
		renv.Success(c, nil)
	})
}

// PurgeOldRecords 清理 api_logs、cron_job_runs 等日志/运行记录表，保留最近 retentionDays 天。
func PurgeOldRecords(ctx context.Context) error {
	db := config.GetDB()
	if db == nil {
		return nil
	}

	cutoff := time.Now().AddDate(0, 0, -retentionDays)
	slog.Info("开始清理过期日志记录", "cutoff", cutoff.Format(time.RFC3339), "retentionDays", retentionDays)

	targets := []struct {
		table    string
		timeCol  string
	}{
		{table: "api_logs", timeCol: "created_at"},
		{table: "cron_job_runs", timeCol: "started_at"},
	}

	for _, t := range targets {
		result := db.WithContext(ctx).Table(t.table).Where(t.timeCol+" < ?", cutoff).Delete(nil)
		if result.Error != nil {
			slog.Error("清理表失败", "table", t.table, "err", result.Error)
			continue
		}
		if result.RowsAffected > 0 {
			slog.Info("清理过期记录", "table", t.table, "deleted", result.RowsAffected)
		}
	}
	return nil
}
