package portfwd

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSshConnectionResponseRedactsSecrets(t *testing.T) {
	conn := &SshConnection{
		Name:       "prod",
		Host:       "10.0.0.1",
		Port:       22,
		Username:   "root",
		Password:   "super-secret-password",
		PrivateKey: "-----BEGIN PRIVATE KEY-----",
		Passphrase: "pass-123",
	}

	resp := toSshConnectionResponse(conn)
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, secret := range []string{"super-secret-password", "BEGIN PRIVATE KEY", "pass-123"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("响应泄露了敏感字段 %q: %s", secret, raw)
		}
	}
	if !resp.HasPassword || !resp.HasPrivateKey || !resp.HasPassphrase {
		t.Fatalf("Has* 标记应保留: %+v", resp)
	}
}
