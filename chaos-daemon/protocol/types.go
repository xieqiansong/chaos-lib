// Package protocol defines the JSON contract between chaos-go and chaos-daemon.
//
// Both sides declare identical DTOs (same JSON tags) — no shared Go module.
// Zero dependency on chaos-go's framework, DB, or config packages.
package protocol

// SyncRule is the authoritative representation of one forwarding rule
// that should be running in the daemon.
type SyncRule struct {
	ID          int           `json:"id"`
	Name        string        `json:"name"`
	Direction   string        `json:"direction"`   // "local" | "remote" | "direct"
	Port        int           `json:"port"`
	BindAddress string        `json:"bind_address"`
	TargetHost  string        `json:"target_host"`
	TargetPort  int           `json:"target_port"`
	SSH         *SSHCredential `json:"ssh,omitempty"` // nil = direct (no SSH)
}

// SSHCredential is a pure snapshot of SSH connection credentials.
// The daemon uses it to dial fresh SSH clients each time — it never caches
// the DB id or keeps any reference to chaos-go data structures.
type SSHCredential struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	AuthType   string `json:"auth_type"`           // "password" | "key"
	Password   string `json:"password,omitempty"`
	PrivateKey string `json:"private_key,omitempty"`
	Passphrase string `json:"passphrase,omitempty"`
}

// SyncRequest is chaos-go → daemon full reconciliation payload.
// Contains ALL rules that should be running. Rules absent from this list
// will be torn down by the daemon.
type SyncRequest struct {
	Version int        `json:"version"`
	SentAt  int64      `json:"sent_at"`
	Rules   []SyncRule `json:"rules"`
}

// SyncResponse is daemon → chaos-go reconciliation result.
type SyncResponse struct {
	Accepted int           `json:"accepted"`
	Added    int           `json:"added"`
	Updated  int           `json:"updated"`
	Removed  int           `json:"removed"`
	Skipped  []SkippedRule `json:"skipped,omitempty"`
}

// SkippedRule records a rule that the daemon refused to start/update
// (e.g. SSH dial failed, port already bound).
type SkippedRule struct {
	RuleID int    `json:"rule_id"`
	Reason string `json:"reason"`
}

// StatusResponse is daemon → chaos-go runtime status snapshot.
type StatusResponse struct {
	Rules []RuleStatus `json:"rules"`
}

// RuleStatus describes a single running rule's observed state.
type RuleStatus struct {
	RuleID            int    `json:"rule_id"`
	Running           bool   `json:"running"`
	LastError         string `json:"last_error"`
	SSHReconnectCount int    `json:"ssh_reconnect_count"`
	StartedAt         int64  `json:"started_at"`
}

// Direction constants — mirrored from chaos-go/internal/domain/portfwd/model.go.
const (
	DirectionLocal  = "local"
	DirectionRemote = "remote"
	DirectionDirect = "direct"
)
