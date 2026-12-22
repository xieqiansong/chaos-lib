// Package httpclient 提供统一的出站 HTTP 客户端构造，避免各模块散落无超时的 http.Client。
package httpclient

import (
	"net/http"
	"time"
)

// DefaultTimeout 是未显式配置超时时的默认值。
const DefaultTimeout = 15 * time.Second

// New 创建带超时的 HTTP 客户端；timeout <= 0 时使用 DefaultTimeout。
// Transport 留空以复用 http.DefaultTransport 的连接池与代理设置。
func New(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return &http.Client{Timeout: timeout}
}
