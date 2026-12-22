package middleware

import (
	"fmt"
	"log/slog"
	"runtime/debug"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/resp"
	"chaos-go/internal/framework/web"
)

// Recover 捕获 handler 内的 panic，记录日志并返回统一 500 信封。
// 若响应已写出则只记录日志，不再重复写响应。
func Recover() web.HandlerFunc {
	return func(c *web.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("请求处理发生 panic",
					"requestId", envelope.RequestID(c),
					"method", c.Request.Method,
					"path", c.Request.URL.Path,
					"panic", fmt.Sprint(rec),
					"stack", string(debug.Stack()),
				)
				if c.Writer.Written() {
					return
				}
				resp.ErrorCode(c, resp.CodeSystemError, "服务器内部错误")
				c.Abort()
			}
		}()
		c.Next()
	}
}
