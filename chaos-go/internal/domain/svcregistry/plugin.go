package svcregistry

import (
	"chaos-go/internal/framework/plugin"
	"chaos-go/internal/framework/web"
)

func init() {
	plugin.Register(plugin.Registration{
		Meta: plugin.Meta{
			ID:           "svcregistry",
			Name:         "服务注册中心",
			Version:      "1.0.0",
			Dependencies: nil,
		},
		Models: []any{&ServiceRegistry{}},
		RegisterRoutes: func(rg *web.RouterGroup) {
			RegisterV1(rg)
		},
	})
}
