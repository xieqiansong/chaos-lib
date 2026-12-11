// Package daemon is chaos-go's client-side integration with chaos-daemon.
//
// DTOs here mirror chaos-daemon/protocol/types.go (identical JSON tags) —
// no shared Go module, only a JSON contract.
package daemon

// Direction constants — mirrored from portfwd/protocol constants.
const (
	DirectionLocal  = "local"
	DirectionRemote = "remote"
	DirectionDirect = "direct"
)

// SyncRule mirrors chaos-daemon/protocol.SyncRule.
type SyncRule struct {
	ID          int           `json:"id"`
	Name        string        `json:"name"`
	Direction   string        `json:"direction"`
	Port        int           `json:"port"`
	BindAddress string        `json:"bind_address"`
	TargetHost  string        `json:"target_host"`
	TargetPort  int           `json:"target_port"`
	SSH         *SSHCredential `json:"ssh,omitempty"`
}

// SSHCredential mirrors chaos-daemon/protocol.SSHCredential.
type SSHCredential struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	AuthType   string `json:"auth_type"`
	Password   string `json:"password,omitempty"`
	PrivateKey string `json:"private_key,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`
}

// SyncRequest mirrors chaos-daemon/protocol.SyncRequest.
type SyncRequest struct {
	Version int        `json:"version"`
	SentAt  int64      `json:"sent_at"`
	Rules   []SyncRule `json:"rules"`
}

// SyncResponse mirrors chaos-daemon/protocol.SyncResponse.
type SyncResponse struct {
	Accepted int           `json:"accepted"`
	Added    int           `json:"added"`
	Updated  int           `json:"updated"`
	Removed  int           `json:"removed"`
	Skipped  []SkippedRule `json:"skipped,omitempty"`
}

// SkippedRule mirrors chaos-daemon/protocol.SkippedRule.
type SkippedRule struct {
	RuleID int    `json:"rule_id"`
	Reason string `json:"reason"`
}

// StatusResponse mirrors chaos-daemon/protocol.StatusResponse.
type StatusResponse struct {
	Rules []RuleStatus `json:"rules"`
}

// RuleStatus mirrors chaos-daemon/protocol.RuleStatus.
type RuleStatus struct {
	RuleID            int    `json:"rule_id"`
	Running           bool   `json:"running"`
	LastError         string `json:"last_error"`
	SSHReconnectCount int    `json:"ssh_reconnect_count"`
	StartedAt         int64  `json:"started_at"`
}
