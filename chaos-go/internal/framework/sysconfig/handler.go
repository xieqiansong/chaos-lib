package sysconfig

import (
	"errors"
	"log/slog"
	"strings"

	"chaos-go/internal/framework/crud"
	"chaos-go/internal/framework/httpx"
	"chaos-go/internal/framework/plugin"
	renv "chaos-go/internal/framework/resp"
	"chaos-go/internal/framework/web"
)

// 业务错误：crud handler 在 before hook 返回 error 时按 400 Bad Request 回前端。
var (
	ErrSectionRequired       = errors.New("section 不能为空")
	ErrConfigKeyRequired     = errors.New("config_key 不能为空")
	ErrAlreadyExists         = errors.New("section + config_key 已存在")
	ErrSectionKeyImmutable   = errors.New("section / config_key 不允许修改，如需变更请删除后新建")
	ErrIDRequired            = errors.New("缺少 id")
)

func init() {
	cfg := crud.Opts[SysConfig]{
		Searchable: []string{"section", "config_key", "value", "description"},
		Sortable:   []string{"id", "section", "config_key", "updated_at"},
		DefaultOrder: "section ASC, config_key ASC",
		Protected:  []string{"Section", "ConfigKey", "section", "config_key"},

		// BeforeCreate：section + config_key 联合唯一校验
		BeforeCreate: func(row *SysConfig) error {
			if strings.TrimSpace(row.Section) == "" {
				return ErrSectionRequired
			}
			if strings.TrimSpace(row.ConfigKey) == "" {
				return ErrConfigKeyRequired
			}
			if _, err := FindByKey(row.Section, row.ConfigKey); err == nil {
				return ErrAlreadyExists
			}
			return nil
		},

		// BeforeUpdate：保护 section/config_key 不被修改
		BeforeUpdate: func(row *SysConfig) error {
			if row.ID == 0 {
				return ErrIDRequired
			}
			cur, err := FindByKey(row.Section, row.ConfigKey)
			if err == nil && cur.ID != row.ID {
				return ErrSectionKeyImmutable
			}
			return nil
		},

		// ToResponse：敏感字段掩码后返回
		ToResponse: func(rows []*SysConfig) any {
			return ToMaskedRows(rows)
		},
	}

	plugin.Register(plugin.Registration{
		Meta: plugin.Meta{
			ID:      "sysconfig",
			Name:    "系统配置",
			Version: "0.1.0",
		},
		Models: []any{&SysConfig{}},
		RegisterRoutes: func(rg *web.RouterGroup) {
			RegisterV1(rg, cfg)
		},
	})
	slog.Info("sysconfig 插件已注册")
}

// RegisterV1 挂载所有路由。
func RegisterV1(rg *web.RouterGroup, opts crud.Opts[SysConfig]) {
	g := crud.RegisterActions[SysConfig](rg, "sys-configs", opts, nil)

	// 额外：返回所有不重复 section 名（给前端做下拉过滤 / Tab）
	g.POST("/sections", sectionsAction)
}

func sectionsAction(c *web.Context) {
	sections, err := ListSections()
	if err != nil {
		if err == errDBUnavailable {
			httpx.MapError(c, err, []httpx.ErrRule{
				{Err: errDBUnavailable, Status: 503, Msg: "数据库不可用"},
			})
			return
		}
		httpx.MapError(c, err, nil)
		return
	}
	renv.Success(c, sections)
}
