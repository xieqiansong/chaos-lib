package svcpull

import (
	"context"
	"time"

	"chaos-go/internal/framework/config"
	"chaos-go/internal/framework/plugin"
	"chaos-go/internal/framework/scheduler"
)

func init() {
	plugin.Register(plugin.Registration{
		Meta: plugin.Meta{
			ID:           "svcpull",
			Name:         "服务注册消费（自动建转发）",
			Version:      "1.0.0",
			Dependencies: []string{"shareddata", "portfwd", "svcregistry"},
			SoftDeps:     []string{"svcpush"}, // 推送先完成，消费再跑
		},
		Tasks: []scheduler.TaskSpec{
			{
				Name:       "SVCEG 自动建转发",
				Cron:       "*/30 * * * * *",
				Timeout:    30 * time.Second,
				SkipIfBusy: true,
				Run: func(ctx context.Context) error {
					RunSync()
					return nil
				},
			},
		},
		Start: func() error {
			// 启动时给 shareddata 一个初始化窗口
			time.Sleep(3 * time.Second)
			RunSync()
			// 权威端额外跑一次本地 registry 的自检
			if cfg := config.GetConfig(); cfg.Portfwd.DefaultGatewaySshId > 0 {
				EnsureFollowsRegistry()
			}
			return nil
		},
	})
}
