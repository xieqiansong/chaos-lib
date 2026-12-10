package svcregistry

import (
	"errors"
	"fmt"
	"strings"

	"chaos-go/internal/framework/crud"
)

var ErrInvalidServiceKey = errors.New("svcregistry: service_key 只允许字母、数字、下划线和连字符")
var ErrServiceKeyExists = errors.New("svcregistry: service_key 已存在")

// 服务暴露方式：local = 客户端本机监听统一端口（ssh -L）；
// remote = 由 exposure_node 在 SSH 服务器侧监听统一端口（ssh -R），默认绑定 0.0.0.0。
const (
	ExposeModeLocal  = "local"
	ExposeModeRemote = "remote"
)

type ServiceRegistry struct {
	crud.BaseModel
	ServiceKey  string `gorm:"size:64;uniqueIndex" json:"ServiceKey"`
	ServiceName string `gorm:"size:128" json:"ServiceName"`
	UnifiedPort int    `json:"UnifiedPort"`
	// ProviderNode 服务主机（跳板机视角可达的地址/主机名），local 模式直接作为 TargetHost。
	ProviderNode string `gorm:"size:64" json:"ProviderNode"`
	InternalPort int    `json:"InternalPort"`
	ExposeMode   string `gorm:"size:16;default:'local'" json:"ExposeMode"`
	// ExposureNode remote 模式的暴露节点（chaos 的 shareddata.node_id），只有该节点会创建 -R 规则。
	ExposureNode string `gorm:"size:64;default:''" json:"ExposureNode"`
	// ForwardHost 实际访问主机：local 模式是跳板机视角，remote 模式是暴露节点视角。
	// 空值 = 自动推断：本机是服务节点时用 localhost，否则用 provider_node。
	// 显式填值时直接覆盖推断（例如 provider_node=win11_hp.lan 时填 localhost）。
	ForwardHost string `gorm:"size:128;default:''" json:"ForwardHost"`
	Category    string `gorm:"size:32" json:"Category"`
	SecureLevel string `gorm:"size:32" json:"SecureLevel"`
	Status      int    `gorm:"default:1" json:"Status"`
	// GatewayHint 隧道使用的 SSH 连接提示（Name / Host 子串匹配）。
	// remote 模式优先按它选择 SSH 服务器；留空时按 provider_node 自动推断。
	GatewayHint string `gorm:"size:64" json:"GatewayHint"`
	Remarks     string `gorm:"type:text" json:"Remarks"`
}

func (ServiceRegistry) TableName() string {
	return "service_registry"
}

func (s *ServiceRegistry) ValidateFields() error {
	s.ServiceKey = strings.TrimSpace(s.ServiceKey)
	if s.ServiceKey == "" {
		return fmt.Errorf("service_key 不能为空")
	}
	for _, r := range s.ServiceKey {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-') {
			return ErrInvalidServiceKey
		}
	}
	s.ServiceName = strings.TrimSpace(s.ServiceName)
	if s.ServiceName == "" {
		s.ServiceName = s.ServiceKey
	}
	if s.UnifiedPort <= 0 || s.UnifiedPort > 65535 {
		return fmt.Errorf("unified_port 必须在 1-65535 之间")
	}
	s.ProviderNode = strings.TrimSpace(s.ProviderNode)
	if s.ProviderNode == "" {
		return fmt.Errorf("provider_node 不能为空")
	}
	if s.InternalPort <= 0 || s.InternalPort > 65535 {
		return fmt.Errorf("internal_port 必须在 1-65535 之间")
	}
	s.ExposeMode = strings.TrimSpace(s.ExposeMode)
	switch s.ExposeMode {
	case "":
		s.ExposeMode = ExposeModeLocal
	case ExposeModeLocal, ExposeModeRemote:
	default:
		return fmt.Errorf("expose_mode 只能为 %s 或 %s", ExposeModeLocal, ExposeModeRemote)
	}
	s.ExposureNode = strings.TrimSpace(s.ExposureNode)
	if s.Status == 0 {
		s.Status = 1
	}
	s.GatewayHint = strings.TrimSpace(s.GatewayHint)
	return nil
}

// ValidateExposeMode 校验与暴露方式相关的组合约束。
// 只用于新建：crud 的 BeforeUpdate 只能拿到 patch 之前的旧行，不能据此判断更新后的状态。
func (s *ServiceRegistry) ValidateExposeMode() error {
	if s.ExposeMode == ExposeModeRemote && s.ExposureNode == "" {
		return fmt.Errorf("remote 模式必须填写 exposure_node")
	}
	return nil
}

// IsActive 返回当前条目是否生效。
func (s *ServiceRegistry) IsActive() bool {
	return s.Status == 1
}
