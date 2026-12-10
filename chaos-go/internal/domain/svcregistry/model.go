package svcregistry

import (
	"errors"
	"fmt"
	"strings"

	"chaos-go/internal/framework/crud"
)

var ErrInvalidServiceKey = errors.New("svcregistry: service_key 只允许字母、数字、下划线和连字符")
var ErrServiceKeyExists = errors.New("svcregistry: service_key 已存在")

type ServiceRegistry struct {
	crud.BaseModel
	ServiceKey   string `gorm:"size:64;uniqueIndex" json:"ServiceKey"`
	ServiceName  string `gorm:"size:128" json:"ServiceName"`
	UnifiedPort  int    `json:"UnifiedPort"`
	ProviderNode string `gorm:"size:64" json:"ProviderNode"`
	InternalPort int    `json:"InternalPort"`
	// ForwardHost 跳板机视角下的实际访问主机。
	// 空值 = 自动推断：provider_node == 本机 node_id → localhost；否则用 provider_node。
	// 显式填值时直接覆盖推断（例如 provider_node=win11_hp.lan 时填 localhost）。
	ForwardHost string `gorm:"size:128;default:''" json:"ForwardHost"`
	Category    string `gorm:"size:32" json:"Category"`
	SecureLevel string `gorm:"size:32" json:"SecureLevel"`
	Status      int    `gorm:"default:1" json:"Status"`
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
	if s.Status == 0 {
		s.Status = 1
	}
	s.GatewayHint = strings.TrimSpace(s.GatewayHint)
	return nil
}

// IsActive 返回当前条目是否生效。
func (s *ServiceRegistry) IsActive() bool {
	return s.Status == 1
}
