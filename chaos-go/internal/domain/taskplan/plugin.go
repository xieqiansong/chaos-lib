package taskplan

import (
	"context"
	"time"

	"chaos-go/internal/framework/plugin"
	"chaos-go/internal/framework/scheduler"
	"chaos-go/internal/framework/web"
)

func init() {
	// DEPRECATED（冻结）：本模块已被 taskflow 取代，前端已下线、存量数据已迁移。
	// 路由暂保留仅为兼容外部 MCP chaos-taskplan；待其切换到 /api/v1/taskflow/* 后整体删除本包。
	// 冻结期间不接受新功能；旧计划均已挂起，巡检不再产生新实例。
	plugin.Register(plugin.Registration{
		Meta: plugin.Meta{
			ID:      "taskplan",
			Name:    "任务计划",
			Version: "1.0.0",
		},
		Models: []any{&TaskPlan{}, &Task{}},
		RegisterRoutes: func(rg *web.RouterGroup) {
			RegisterV1(rg)
		},
		Tasks: []scheduler.TaskSpec{
			{
				Name:       "任务计划扫描",
				Cron:       "0 */5 * * * *",
				Timeout:    30 * time.Second,
				SkipIfBusy: true,
				Run: func(ctx context.Context) error {
					SweepScheduledTaskPlans(ctx)
					return nil
				},
			},
		},
	})
}
