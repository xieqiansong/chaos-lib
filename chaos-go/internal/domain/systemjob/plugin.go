package systemjob

import (
	"context"
	"time"

	"chaos-go/internal/framework/plugin"
	"chaos-go/internal/framework/scheduler"
	"chaos-go/internal/framework/web"
)

func init() {
	plugin.Register(plugin.Registration{
		Meta: plugin.Meta{
			ID:           "systemjob",
			Name:         "系统任务",
			Version:      "1.0.0",
			Dependencies: []string{"taskplan", "portfwd"},
		},
		RegisterRoutes: func(rg *web.RouterGroup) {
			RegisterV1(rg)
		},
		Tasks: []scheduler.TaskSpec{
			{
				Name:       "日志清理",
				Cron:       "0 0 */4 * * *",
				Timeout:    30 * time.Second,
				RunOnStart: false,
				SkipIfBusy: true,
				Run: func(ctx context.Context) error {
					return PurgeOldRecords(ctx)
				},
			},
		},
	})
}
