package daemon

import (
	"log/slog"

	"chaos-go/internal/framework/config"
	"gorm.io/gorm"
)

// ErrDBUnavailable is returned when config.DB() returns an error.
var ErrDBUnavailable = errDBUnavailable{}

type errDBUnavailable struct{}

func (errDBUnavailable) Error() string { return "daemon: db unavailable" }

func db() (*gorm.DB, error) {
	g, err := config.DB()
	if err != nil {
		return nil, ErrDBUnavailable
	}
	return g, nil
}

type pfRow struct {
	ID              int    `gorm:"column:id"`
	Name            string `gorm:"column:name"`
	Direction       string `gorm:"column:direction"`
	Port            int    `gorm:"column:port"`
	BindAddress     string `gorm:"column:bind_address"`
	TargetHost      string `gorm:"column:target_host"`
	TargetPort      int    `gorm:"column:target_port"`
	SshConnectionId int    `gorm:"column:ssh_connection_id"`
}

type sshRow struct {
	Host       string `gorm:"column:host"`
	Port       int    `gorm:"column:port"`
	Username   string `gorm:"column:username"`
	AuthType   string `gorm:"column:auth_type"`
	Password   string `gorm:"column:password"`
	PrivateKey string `gorm:"column:private_key"`
	Passphrase string `gorm:"column:passphrase"`
}

func loadEnabledPortForwards() ([]pfRow, error) {
	g, err := db()
	if err != nil {
		return nil, err
	}
	// 必须显式过滤 is_deleted：Table() + 匿名结构体不会触发 GORM 的软删除条件，
	// 否则已删除但 status 仍为 true 的规则会被一直推给 daemon 变成僵尸转发。
	var rows []pfRow
	if err := g.Table("port_forwarding").
		Where("status = ? AND is_deleted = 0", true).
		Order("sort_order ASC, id ASC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// findSSHCredential 读取一条未删除的 SSH 连接凭据；不存在时返回 (nil, false, nil)。
func findSSHCredential(id int) (*sshRow, bool, error) {
	g, err := db()
	if err != nil {
		return nil, false, err
	}
	var conn sshRow
	if err := g.Table("ssh_connections").
		Where("id = ? AND is_deleted = 0", id).
		First(&conn).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, false, nil
		}
		return nil, false, err
	}
	return &conn, true, nil
}

func updateForwardLastErrors(rules map[int]string) {
	g, err := db()
	if err != nil {
		return
	}
	// Always write the observed last_error (including empty = cleared).
	// Raw SQL — avoid importing portfwd package (prevents import cycle).
	for ruleID, lastErr := range rules {
		res := g.Table("port_forwarding").
			Where("id = ?", ruleID).
			Update("last_error", lastErr)
		if res.Error != nil {
			slog.Warn("daemon plugin: status writeback failed",
				"ruleId", ruleID, "err", res.Error)
		}
	}
}
