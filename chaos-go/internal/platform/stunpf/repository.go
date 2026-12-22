package stunpf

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

func findStunDirectForward(name string) (*portfwd.PortForwarding, bool) {
	g, err := db()
	if err != nil {
		return nil, false
	}
	var rule portfwd.PortForwarding
	if err := g.Where("name = ? AND source = ? AND direction = ?",
		name, portfwd.SourceStun, portfwd.DirectionDirect).First(&rule).Error; err != nil {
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

func deleteForward(rule *portfwd.PortForwarding) error {
	g, err := db()
	if err != nil {
		return err
	}
	return g.Delete(rule).Error
}

// updateLegacyStunSource 回填历史 STUN 自动规则的来源标记。
func updateLegacyStunSource() (int64, error) {
	g, err := db()
	if err != nil {
		return 0, err
	}
	res := g.Model(&portfwd.PortForwarding{}).
		Where("direction = ?", portfwd.DirectionDirect).
		Where("(source = ? OR source = '' OR source IS NULL)", portfwd.SourceManual).
		Where("(remark LIKE ? OR name LIKE ?)", "[STUN]%", "stun.%").
		Update("source", portfwd.SourceStun)
	return res.RowsAffected, res.Error
}
