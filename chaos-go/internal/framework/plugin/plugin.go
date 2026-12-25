package plugin

import (
	"chaos-go/internal/framework/config"
	"chaos-go/internal/framework/scheduler"
	"chaos-go/internal/framework/web"

	"gorm.io/gorm"
)

type Meta struct {
	ID           string
	Name         string
	Version      string
	Dependencies []string

	SoftDeps []string

	Disabled bool
}

func (m Meta) IsEnabled() bool { return !m.Disabled }

type Registration struct {
	Meta           Meta
	Models         []any
	Configure      func(cfg *config.AppConfig) error
	RegisterRoutes func(rg *web.RouterGroup)
	Tasks          []scheduler.TaskSpec
	// Migrate 在 AutoMigrate 全部模型之后执行，用于方言相关的补充 DDL（如 PG 上无法用
	// gorm tag 表达的索引类型）。失败只记录日志，不影响其余插件和启动流程。
	Migrate        func(db *gorm.DB) error
	Start          func() error
	Stop           func() error
}
