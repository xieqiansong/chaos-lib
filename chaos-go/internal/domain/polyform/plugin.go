// Package polyform 仅作为元数据空壳插件登记，用于插件清单/前端入口展示。
// 格式转换逻辑在前端工具中实现，本包未注册后端路由与数据模型。
package polyform

import "chaos-go/internal/framework/plugin"

func init() {
	plugin.Register(plugin.Registration{
		Meta: plugin.Meta{
			ID:           "polyform",
			Name:         "格式转换",
			Version:      "1.0.0",
			Dependencies: nil,
		},
	})
}
