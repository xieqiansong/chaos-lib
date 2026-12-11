package sysconfig

import "errors"

// Sentinel errors —— 与 HTTP 层解耦，handler 层按需映射状态码。
var (
	errDBUnavailable = errors.New("sysconfig: 数据库不可用")
)

// MaskPlaceholder 敏感字段在 GET 接口返回时的值。
const MaskPlaceholder = "******"

// Masked 返回掩码后的记录副本；is_secret=true 时 Value 替换为 MaskPlaceholder。
func Masked(row *SysConfig) SysConfig {
	cp := *row
	if cp.IsSecret {
		cp.Value = MaskPlaceholder
	}
	return cp
}

// ToMaskedRows 批量掩码。
func ToMaskedRows(rows []*SysConfig) []SysConfig {
	out := make([]SysConfig, 0, len(rows))
	for _, r := range rows {
		out = append(out, Masked(r))
	}
	return out
}
