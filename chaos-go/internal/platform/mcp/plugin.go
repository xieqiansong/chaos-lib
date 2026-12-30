// Package mcp 把 taskflow 的高频能力以 MCP (Model Context Protocol)
// streamable-http 端点暴露出去，供 AI 客户端（TRAE / Claude 等）直接调用。
//
// 协议最小实现：POST /mcp，JSON-RPC 2.0，支持 initialize / tools/list / tools/call。
// 不依赖第三方 MCP SDK，直接复用现有 web.RouterGroup 与 taskflow service 层。
package mcp

import (
	"chaos-go/internal/framework/plugin"
	"chaos-go/internal/framework/web"
)

func init() {
	plugin.Register(plugin.Registration{
		Meta: plugin.Meta{
			ID:      "mcp",
			Name:    "MCP 端点",
			Version: "1.0.0",
		},
		RegisterRoutes: func(rg *web.RouterGroup) {
			rg.POST("/mcp", handleMCP)
		},
	})
}
