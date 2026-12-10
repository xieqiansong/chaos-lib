package svcpush

import (
	"context"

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
			svcregistry.OnServiceChanged = OnRegistryChange
			PushAll()
			return nil
		},
		Tasks: []scheduler.TaskSpec{
			{
				Name: "SVCPUSH 定时重推",
				Cron: "0 * * * * *",
				Run:  func(ctx context.Context) error { PushAll(); return nil },
			},
		},
	})
}
