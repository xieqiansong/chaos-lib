package middleware

import (
	"crypto/subtle"
	"strings"

	"chaos-go/internal/framework/config"
	renv "chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/resp"
	"chaos-go/internal/framework/web"
)

func AuthMiddleware() web.HandlerFunc {
	return func(c *web.Context) {
		auth := config.GetConfig().Auth
		expected := auth.EffectiveToken()
		if expected == "" {
			c.Next()
			return
		}
		token := extractToken(c)
		if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(expected)) != 1 {
			resp.ErrorCode(c, resp.CodeUnauthorized, "未登录或凭证无效")
			c.Abort()
			return
		}

		if auth.DenyAction(actionName(c)) {
			resp.ErrorCode(c, resp.CodeForbidden, "无权限执行该操作")
			c.Abort()
			return
		}
		c.Next()
	}
}

func extractToken(c *web.Context) string {
	if auth := c.GetHeader("Authorization"); strings.HasPrefix(auth, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
	}
	if t := c.GetHeader("X-Access-Token"); t != "" {
		return t
	}
	if m := renv.GetMetaMap(c); m != nil {
		if v, ok := m["token"].(string); ok {
			return v
		}
	}
	return ""
}

func actionName(c *web.Context) string {
	if a := renv.GetAction(c); a != "" {
		return a
	}
	parts := strings.Split(strings.Trim(c.Request.URL.Path, "/"), "/")
	if len(parts) >= 2 {
		return parts[len(parts)-1]
	}
	return ""
}