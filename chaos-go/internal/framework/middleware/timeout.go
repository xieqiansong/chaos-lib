package middleware

import (
	"context"
	"time"

	"chaos-go/internal/framework/web"
)

// Timeout 为请求上下文附加超时截止时间；后续 service/repository 使用 ctx 后即自动生效。
func Timeout(d time.Duration) web.HandlerFunc {
	return func(c *web.Context) {
		if d <= 0 {
			c.Next()
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), d)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}
