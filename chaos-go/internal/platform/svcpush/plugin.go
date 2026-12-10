package svcpush

import (
	"chaos-go/internal/domain/svcregistry"
	"chaos-go/internal/framework/plugin"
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
	})
}
