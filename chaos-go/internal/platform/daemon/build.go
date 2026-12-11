package daemon

import (
	"log/slog"
	"strings"
	"time"

	"chaos-go/internal/framework/config"
)

// BuildSyncRequest assembles the authoritative rule snapshot from the DB.
// Uses raw SQL exclusively — never imports portfwd domain package — to avoid
// an import cycle (portfwd → daemon → portfwd).
//
// For each enabled rule it fetches the SSH credential row and inlines it
// (daemon is stateless — it receives everything it needs in the payload).
//
// Rules whose linked SSH connection no longer exists are silently dropped:
// daemon.BuildSyncRequest() relies on GuardSshConnDeletion at rule-edit time
// to prevent deletion of SSH connections that are in use.
func BuildSyncRequest() (SyncRequest, error) {
	db := config.GetDB()
	if db == nil {
		return SyncRequest{}, ErrDBUnavailable
	}

	// Step 1: get enabled port_forwarding rules
	// 必须显式过滤 is_deleted：Table() + 匿名结构体不会触发 GORM 的软删除条件，
	// 否则已删除但 status 仍为 true 的规则会被一直推给 daemon 变成僵尸转发。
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
	var rows []pfRow
	if err := db.Table("port_forwarding").
		Where("status = ? AND is_deleted = 0", true).
		Order("sort_order ASC, id ASC").
		Find(&rows).Error; err != nil {
		return SyncRequest{}, err
	}

	syncRules := make([]SyncRule, 0, len(rows))
	for _, r := range rows {
		sr := SyncRule{
			ID:          r.ID,
			Name:        r.Name,
			Direction:   r.Direction,
			Port:        r.Port,
			BindAddress: effectiveBindAddress(r.BindAddress, r.Direction),
			TargetHost:  r.TargetHost,
			TargetPort:  r.TargetPort,
		}

		if r.Direction != DirectionDirect {
			type sshRow struct {
				Host       string `gorm:"column:host"`
				Port       int    `gorm:"column:port"`
				Username   string `gorm:"column:username"`
				AuthType   string `gorm:"column:auth_type"`
				Password   string `gorm:"column:password"`
				PrivateKey string `gorm:"column:private_key"`
				Passphrase string `gorm:"column:passphrase"`
			}
			var conn sshRow
			if err := db.Table("ssh_connections").
				Where("id = ? AND is_deleted = 0", r.SshConnectionId).
				First(&conn).Error; err != nil {
				slog.Warn("BuildSyncRequest: SSH connection missing, skipping rule",
					"ruleId", r.ID, "sshConnId", r.SshConnectionId, "err", err)
				continue
			}
			sr.SSH = &SSHCredential{
				Host:       conn.Host,
				Port:       normalizeSshPort(conn.Port),
				Username:   conn.Username,
				AuthType:   conn.AuthType,
				Password:   conn.Password,
				PrivateKey: conn.PrivateKey,
				Passphrase: conn.Passphrase,
			}
		}
		syncRules = append(syncRules, sr)
	}

	return SyncRequest{
		Version: 1,
		SentAt:  time.Now().Unix(),
		Rules:   syncRules,
	}, nil
}

// effectiveBindAddress mirrors portfwd.(*PortForwarding).displayBindAddress()
// without importing the portfwd package (avoids import cycle).
func effectiveBindAddress(bindAddress, direction string) string {
	if strings.TrimSpace(bindAddress) != "" {
		return bindAddress
	}
	switch direction {
	case DirectionRemote:
		return "127.0.0.1"
	case DirectionDirect:
		return "0.0.0.0"
	default:
		return "0.0.0.0" // local
	}
}

func normalizeSshPort(port int) int {
	if port <= 0 {
		return 22
	}
	return port
}

// ErrDBUnavailable is returned when config.GetDB() returns nil.
var ErrDBUnavailable = errDBUnavailable{}

type errDBUnavailable struct{}

func (errDBUnavailable) Error() string { return "daemon: db unavailable" }
