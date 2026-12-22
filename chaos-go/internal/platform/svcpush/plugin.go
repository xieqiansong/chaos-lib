package svcpush

import (
	"context"
	"time"

	"chaos-go/internal/domain/svcregistry"
	"chaos-go/internal/framework/plugin"
	"chaos-go/internal/framework/scheduler"
)

func init() {
	plugin.Register(plugin.Registration{
		Meta: plugin.Meta{
			ID:           "svcpush",
			Name:         "服务注册推送",
			Version:      "1.0.0",
			Dependencies: []string{"shareddata", "svcregistry"},
		},
		Start: func() error {
			// 只注册变更回调，不主动 PushAll——定时任务每分钟重推完全覆盖。
			svcregistry.OnServiceChanged = OnRegistryChange
			return nil
		},
		Tasks: []scheduler.TaskSpec{
			{
				Name:       "SVCPUSH 定时重推",
				Cron:       "0 * * * * *",
				Timeout:    30 * time.Second,
				SkipIfBusy: true,
				Run:        func(ctx context.Context) error { PushAll(); return nil },
			},
		},
	})
}
