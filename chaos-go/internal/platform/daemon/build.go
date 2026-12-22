package daemon

import (
	"log/slog"
	"strings"
	"time"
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
	rows, err := loadEnabledPortForwards()
	if err != nil {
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
			conn, ok, err := findSSHCredential(r.SshConnectionId)
			if err != nil || !ok {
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
