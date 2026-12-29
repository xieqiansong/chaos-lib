// Package dashboard 仅作为元数据空壳插件登记，用于插件清单/前端入口展示。
// 看板统计接口落在 internal/domain/taskflow（stats/*）等模块中，本包未注册任何路由。
package dashboard

import "chaos-go/internal/framework/plugin"

func init() {
	plugin.Register(plugin.Registration{
		Meta: plugin.Meta{
			ID:           "dashboard",
			Name:         "看板",
			Version:      "1.0.0",
			Dependencies: nil,
		},
	})
}
