package daemon

import (
	"context"
	"testing"

	"chaos-go/internal/framework/testutil"
)

type fakeDaemonClient struct {
	statusResp StatusResponse
	syncResp   SyncResponse
	syncErr    error
	statusErr  error
}

func (f *fakeDaemonClient) Healthz(ctx context.Context) error { return nil }
func (f *fakeDaemonClient) Sync(ctx context.Context, req SyncRequest) (SyncResponse, error) {
	return f.syncResp, f.syncErr
}
func (f *fakeDaemonClient) Status(ctx context.Context) (StatusResponse, error) {
	return f.statusResp, f.statusErr
}

func TestDoStatusWritesLastError(t *testing.T) {
	db := testutil.NewTestDB(t)
	if err := db.Exec("CREATE TABLE port_forwarding (id INTEGER PRIMARY KEY, last_error TEXT)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO port_forwarding (id, last_error) VALUES (7, 'old'), (8, 'keep')").Error; err != nil {
		t.Fatal(err)
	}

	old := GlobalClient
	defer func() { GlobalClient = old }()
	GlobalClient = &fakeDaemonClient{statusResp: StatusResponse{Rules: []RuleStatus{{RuleID: 7, LastError: "boom"}}}}

	doStatus(context.Background())

	var lastErr string
	db.Raw("SELECT last_error FROM port_forwarding WHERE id = 7").Scan(&lastErr)
	if lastErr != "boom" {
		t.Fatalf("doStatus 应回写 last_error=boom，得到 %q", lastErr)
	}
	// 不在快照里的规则保持原值
	var keep string
	db.Raw("SELECT last_error FROM port_forwarding WHERE id = 8").Scan(&keep)
	if keep != "keep" {
		t.Fatalf("未上报规则不应被改动，得到 %q", keep)
	}
}

func TestGlobalClientNilGuards(t *testing.T) {
	old := GlobalClient
	defer func() { GlobalClient = old }()
	GlobalClient = nil

	DoSync()
	DoStatus()
	if running, lastErr, _, _ := SyncAndCheck(context.Background(), 1); running || lastErr != "" {
		t.Fatalf("无 daemon 客户端时 SyncAndCheck 应返回零值")
	}
}
