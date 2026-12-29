package taskflow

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
			ID:      "taskflow",
			Name:    "任务流",
			Version: "1.0.0",
		},
		Models: []any{&Project{}, &Task{}, &Schedule{}, &Occurrence{}, &Card{}, &Event{}},
		RegisterRoutes: func(rg *web.RouterGroup) {
			RegisterV1(rg)
		},
		Tasks: []scheduler.TaskSpec{
			{
				Name:       "taskflow 排期巡检",
				Cron:       "0 * * * * *", // 每分钟
				Timeout:    30 * time.Second,
				SkipIfBusy: true,
				RunOnStart: true,
				Run: func(ctx context.Context) error {
					Sweep(ctx)
					return nil
				},
			},
		},
	})
}