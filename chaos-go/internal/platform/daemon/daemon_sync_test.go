package daemon_test

import (
	"testing"

	"chaos-go/internal/domain/portfwd"
	"chaos-go/internal/framework/crud"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/platform/daemon"
)

func TestBuildSyncRequestFromDB(t *testing.T) {
	db := testutil.NewTestDB(t, &portfwd.PortForwarding{}, &portfwd.SshConnection{})

	ssh := &portfwd.SshConnection{
		BaseModel: crud.BaseModel{ID: 10},
		Name:      "jumper", Host: "10.0.0.2", Port: 0, Username: "root",
		AuthType: "password", Password: "pw",
	}
	if err := db.Create(ssh).Error; err != nil {
		t.Fatalf("create ssh: %v", err)
	}

	mk := func(id int, name, dir string, sshID int, bind string, status bool) {
		row := &portfwd.PortForwarding{
			BaseModel: crud.BaseModel{ID: id}, Name: name, Direction: dir, Port: 20000 + id,
			BindAddress: bind, TargetHost: "10.0.0.3", TargetPort: 8080,
			SshConnectionId: sshID, Status: status, Source: portfwd.SourceManual,
		}
		if err := db.Create(row).Error; err != nil {
			t.Fatalf("create rule %d: %v", id, err)
		}
	}
	mk(1, "local-rule", portfwd.DirectionLocal, ssh.ID, "", true)
	mk(2, "remote-rule", portfwd.DirectionRemote, ssh.ID, "", true)
	mk(3, "direct-rule", portfwd.DirectionDirect, 0, "127.0.0.1", true)
	mk(4, "disabled-rule", portfwd.DirectionLocal, ssh.ID, "", false)
	mk(5, "missing-ssh", portfwd.DirectionLocal, 999, "", true)

	req, err := daemon.BuildSyncRequest()
	if err != nil {
		t.Fatalf("BuildSyncRequest: %v", err)
	}
	if req.Version != 1 || req.SentAt == 0 {
		t.Fatalf("请求头不正确: %+v", req)
	}
	if len(req.Rules) != 3 {
		t.Fatalf("应输出 3 条规则（disabled/missing-ssh 被过滤），得到 %d: %+v", len(req.Rules), req.Rules)
	}

	byID := map[int]daemon.SyncRule{}
	for _, r := range req.Rules {
		byID[r.ID] = r
	}
	local := byID[1]
	if local.BindAddress != "0.0.0.0" || local.SSH == nil || local.SSH.Host != "10.0.0.2" ||
		local.SSH.Port != 22 || local.SSH.Password != "pw" {
		t.Fatalf("local 规则不正确: %+v", local)
	}
	remote := byID[2]
	if remote.BindAddress != "127.0.0.1" || remote.SSH == nil {
		t.Fatalf("remote 规则不正确: %+v", remote)
	}
	direct := byID[3]
	if direct.SSH != nil || direct.BindAddress != "127.0.0.1" || direct.TargetPort != 8080 {
		t.Fatalf("direct 规则不正确: %+v", direct)
	}
	if _, ok := byID[4]; ok {
		t.Fatalf("disabled 规则不应出现")
	}
	if _, ok := byID[5]; ok {
		t.Fatalf("缺少 SSH 的规则不应出现")
	}
}
