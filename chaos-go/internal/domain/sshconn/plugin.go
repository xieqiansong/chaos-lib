// Package sshconn 仅作为元数据空壳插件登记，用于插件清单/前端入口展示。
// SSH 连接相关后端接口与数据模型随 internal/domain/portfwd 挂载。
package sshconn

import "chaos-go/internal/framework/plugin"

func init() {
	plugin.Register(plugin.Registration{
		Meta: plugin.Meta{
			ID:           "sshconn",
			Name:         "SSH连接",
			Version:      "1.0.0",
			Dependencies: nil,
		},
	})
}
