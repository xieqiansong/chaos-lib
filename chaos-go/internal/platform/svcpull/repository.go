package svcpull

import (
	"chaos-go/internal/domain/portfwd"
	"chaos-go/internal/framework/config"
	"gorm.io/gorm"
)

func db() (*gorm.DB, error) {
	g, err := config.DB()
	if err != nil {
		return nil, err
	}
	return g, nil
}

func dbAvailable() bool {
	_, err := db()
	return err == nil
}

// findForwardByName 按规则名查找本地转发；不存在或查询失败返回 false。
func findForwardByName(name string) (*portfwd.PortForwarding, bool) {
	g, err := db()
	if err != nil {
		return nil, false
	}
	var rule portfwd.PortForwarding
	if err := g.Where("name = ?", name).First(&rule).Error; err != nil {
		return nil, false
	}
	return &rule, true
}

func createForward(rule *portfwd.PortForwarding) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Create(rule).Error
}

func saveForward(rule *portfwd.PortForwarding) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Save(rule).Error
}

func updateForwardSource(rule *portfwd.PortForwarding, source string) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Model(rule).Update("source", source).Error
}
