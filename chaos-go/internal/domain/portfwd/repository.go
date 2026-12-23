package portfwd

import (
	"context"
	"errors"

	"chaos-go/internal/framework/config"
	"gorm.io/gorm"
)

func db(ctx context.Context) (*gorm.DB, error) {
	g, err := config.DB()
	if err != nil {
		return nil, ErrDBUnavailable
	}
	return g.WithContext(ctx), nil
}

func isNotFound(err error) bool {
	return errors.Is(err, gorm.ErrRecordNotFound)
}

func SshConnExists(ctx context.Context, id int) (bool, error) {
	g, err := db(ctx)
	if err != nil {
		return false, err
	}
	var conn SshConnection
	if err := g.First(&conn, "id = ?", id).Error; err != nil {
		if isNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func FindSshConnByID(ctx context.Context, id int) (*SshConnection, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var conn SshConnection
	if err := g.First(&conn, "id = ?", id).Error; err != nil {
		if isNotFound(err) {
			return nil, ErrConnNotFound
		}
		return nil, err
	}
	return &conn, nil
}

func FindAllSshConns(ctx context.Context) ([]SshConnection, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var conns []SshConnection
	if err := g.Order("id ASC").Find(&conns).Error; err != nil {
		return nil, err
	}
	return conns, nil
}

func CountPortForwardingsByConn(ctx context.Context, connID int) (int64, error) {
	g, err := db(ctx)
	if err != nil {
		return 0, err
	}
	var count int64
	if err := g.Model(&PortForwarding{}).
		Where("ssh_connection_id = ?", connID).
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func FindPortForwardingByID(ctx context.Context, id int) (*PortForwarding, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rule PortForwarding
	if err := g.First(&rule, "id = ?", id).Error; err != nil {
		if isNotFound(err) {
			return nil, ErrRuleNotFound
		}
		return nil, err
	}
	return &rule, nil
}

func FindEnabledPortForwardings(ctx context.Context) ([]PortForwarding, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rules []PortForwarding
	if err := g.Where("status = ?", true).
		Order("sort_order ASC, id ASC").Find(&rules).Error; err != nil {
		return nil, err
	}
	return rules, nil
}

func FindPortForwardingsBySource(ctx context.Context, source string) ([]PortForwarding, error) {
	g, err := db(ctx)
	if err != nil {
		return nil, err
	}
	var rules []PortForwarding
	if err := g.Where("source = ?", source).Order("id ASC").Find(&rules).Error; err != nil {
		return nil, err
	}
	return rules, nil
}

func DeletePortForwarding(ctx context.Context, rule *PortForwarding) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Delete(rule).Error
}

func SavePortForwarding(ctx context.Context, rule *PortForwarding) error {
	g, err := db(ctx)
	if err != nil {
		return err
	}
	return g.Save(rule).Error
}
