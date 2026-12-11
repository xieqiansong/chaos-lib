package portfwd

// PortForwardingResponse is the API wire format for a port-forwarding rule.
// Status and Running are intentionally split:
//   - Status: user-intended enable/disable (from DB, toggled by the switch)
//   - Running: actual runtime state observed from chaos-daemon or GlobalPortForwarder
type PortForwardingResponse struct {
	ID                int    `json:"ID"`
	Name              string `json:"Name"`
	Direction         string
	Port              int
	BindAddress       string
	TargetHost        string
	TargetPort        int
	SshConnectionId   int
	SortOrder         int
	Status            bool   `json:"Status"`            // 用户期望启停（DB）
	Running           bool   `json:"Running"`           // 实际运行状态（daemon/runtime）
	Source            string
	LastError         string // 最近一次运行时错误（daemon 回写）
	SSHReconnectCount int    // daemon 内 SSH 隧道重建次数
	StartedAt         int64  // daemon 内该 rule 最近一次 AddForward 的 unix 时间戳
	Remark            string
}

type SshConnectionResponse struct {
	ID            int    `json:"ID"`
	Name          string `json:"Name"`
	Host          string
	Port          int
	Username      string
	AuthType      string
	Remark        string
	HasPassword   bool
	HasPrivateKey bool
	HasPassphrase bool
}

type SshTestResult struct {
	SshAddr       string `json:"sshAddr"`
	ServerVersion string `json:"serverVersion"`
	RemoteAddr    string `json:"remoteAddr"`
}

// toPortForwardingResponse maps a DB model + runtime observation → wire DTO.
// running / lastErr / reconnects / startedAt come from the runtime layer
// (chaos-daemon or legacy GlobalPortForwarder), not from the DB.
func toPortForwardingResponse(pf *PortForwarding, running bool, lastErr string, reconnects int, startedAt int64) PortForwardingResponse {
	return PortForwardingResponse{
		ID:                pf.ID,
		Name:              pf.Name,
		Direction:         pf.Direction,
		Port:              pf.Port,
		BindAddress:       pf.displayBindAddress(),
		TargetHost:        pf.TargetHost,
		TargetPort:        pf.TargetPort,
		SshConnectionId:   pf.SshConnectionId,
		SortOrder:         pf.SortOrder,
		Status:            pf.Status,     // DB：用户期望
		Running:           running,       // runtime：实际状态
		Source:            pf.Source,
		LastError:         lastErr,
		SSHReconnectCount: reconnects,
		StartedAt:         startedAt,
		Remark:            pf.Remark,
	}
}

func toSshConnectionResponse(conn *SshConnection) SshConnectionResponse {
	return SshConnectionResponse{
		ID:            conn.ID,
		Name:          conn.Name,
		Host:          conn.Host,
		Port:          conn.normalizedPort(),
		Username:      conn.Username,
		AuthType:      conn.AuthType,
		Remark:        conn.Remark,
		HasPassword:   conn.Password != "",
		HasPrivateKey: conn.PrivateKey != "",
		HasPassphrase: conn.Passphrase != "",
	}
}

func sshConnsToResponse(rows []*SshConnection) any {
	out := make([]SshConnectionResponse, 0, len(rows))
	for _, c := range rows {
		out = append(out, toSshConnectionResponse(c))
	}
	return out
}
