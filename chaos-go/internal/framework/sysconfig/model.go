package sysconfig

import (
	"chaos-go/internal/framework/crud"
)

// SysConfig 系统配置记录（纯 KV 表）。
//
// 与 config.yaml 完全解耦：当前阶段只做"配置记录"，不驱动运行时行为。
// 后续接入时由读取层（而非表结构）负责类型转换、校验、定义注册与掩码加密。
type SysConfig struct {
	crud.BaseModel

	// Section 分组，对应 config.yaml 的顶层键（mqtt / supabase / deepseek / lucky / shareddata / captcha / feature / log / pprof / stun / portfwd 等）
	Section string `json:"Section"`

	// ConfigKey 分组内的键（broker / enabled / api_key …），不带 section 前缀
	ConfigKey string `json:"ConfigKey"`

	// Value 原始字符串值；JSON 结构（mqtt.additional / shareddata.providers）直接序列化存
	Value string `json:"Value"`

	// DataType 数据类型提示（string / bool / int / json / url），纯记录期仅 UI 提示，不做校验
	DataType string `json:"DataType"`

	// IsSecret 是否敏感（密钥/token），GET 时返回掩码
	IsSecret bool `json:"IsSecret" gorm:"default:false"`

	// Description 说明/示例
	Description string `json:"Description"`

	// Remark 用户备注
	Remark string `json:"Remark"`
}

func (SysConfig) TableName() string { return "sys_configs" }
