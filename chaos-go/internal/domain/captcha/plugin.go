package captcha

import (
	"chaos-go/internal/framework/plugin"
	"chaos-go/internal/framework/web"
)

func init() {
	plugin.Register(plugin.Registration{
		Meta: plugin.Meta{
			ID:      "captcha",
			Name:    "万能验证码识别后端",
			Version: "1.0.0",
		},
		Models: []any{&CaptchaRule{}},
		RegisterRoutes: func(rg *web.RouterGroup) {
			g := rg.Group("/captcha-server")
			g.POST("/captchaHostQuery", QueryRuleHandler)
			g.POST("/captchaHostAdd", AddRuleHandler)
			g.POST("/captchaHostDel", DelRuleHandler)
			g.POST("/hello", RecognizeHandler)
		},
	})
}
