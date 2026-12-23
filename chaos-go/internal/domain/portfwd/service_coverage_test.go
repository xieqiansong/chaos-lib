package portfwd

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"

	"chaos-go/internal/framework/crud"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/platform/daemon"

	"gorm.io/gorm"
)

type fakeDaemonClient struct {
	statusResp  daemon.StatusResponse
	statusErr   error
	syncResp    daemon.SyncResponse
	syncErr     error
	healthzErr  error
	syncCalls   int
	statusCalls int
	lastSyncReq daemon.SyncRequest
}

func (f *fakeDaemonClient) Healthz(ctx context.Context) error {
	return f.healthzErr
}

func (f *fakeDaemonClient) Sync(ctx context.Context, req daemon.SyncRequest) (daemon.SyncResponse, error) {
	f.syncCalls++
	f.lastSyncReq = req
	return f.syncResp, f.syncErr
}

func (f *fakeDaemonClient) Status(ctx context.Context) (daemon.StatusResponse, error) {
	f.statusCalls++
	return f.statusResp, f.statusErr
}

func swapGlobalPortForwarder(t *testing.T) *PortForwarder {
	t.Helper()
	old := GlobalPortForwarder
	pf := NewPortForwarder()
	GlobalPortForwarder = pf
	t.Cleanup(func() {
		pf.StopAll()
		GlobalPortForwarder = old
	})
	return pf
}

func pfSaveConn(t *testing.T, db *gorm.DB, conn SshConnection) *SshConnection {
	t.Helper()
	if err := db.Create(&conn).Error; err != nil {
		t.Fatalf("create ssh conn: %v", err)
	}
	return &conn
}

func pfSaveRule(t *testing.T, db *gorm.DB, rule PortForwarding) *PortForwarding {
	t.Helper()
	if err := db.Create(&rule).Error; err != nil {
		t.Fatalf("create rule: %v", err)
	}
	return &rule
}

func TestPortfwdRepositoryValidationAndGuards(t *testing.T) {
	db := testutil.NewTestDB(t, &SshConnection{}, &PortForwarding{})

	// 空库查询
	if conns, err := FindAllSshConns(context.Background()); err != nil || len(conns) != 0 {
		t.Fatalf("空库 FindAllSshConns 不正确: %+v err=%v", conns, err)
	}
	if ok, err := SshConnExists(context.Background(), 1); err != nil || ok {
		t.Fatalf("不存在连接 SshConnExists 应为 false: ok=%v err=%v", ok, err)
	}
	if _, err := FindSshConnByID(context.Background(), 1); !errors.Is(err, ErrConnNotFound) {
		t.Fatalf("不存在连接应返回 ErrConnNotFound，得到 %v", err)
	}
	if _, err := FindPortForwardingByID(context.Background(), 1); !errors.Is(err, ErrRuleNotFound) {
		t.Fatalf("不存在规则应返回 ErrRuleNotFound，得到 %v", err)
	}
	if rules, err := FindEnabledPortForwardings(context.Background()); err != nil || len(rules) != 0 {
		t.Fatalf("空库 FindEnabledPortForwardings 不正确: len=%d err=%v", len(rules), err)
	}
	if rules, err := FindPortForwardingsBySource(context.Background(), "svcreg:x"); err != nil || len(rules) != 0 {
		t.Fatalf("空库 FindPortForwardingsBySource 不正确: len=%d err=%v", len(rules), err)
	}

	conn := &SshConnection{Name: "c1", Host: "10.0.0.1", Username: "u", AuthType: AuthTypePassword, Password: "p"}
	if err := ValidateSshConnForCreate(conn); err != nil {
		t.Fatalf("ValidateSshConnForCreate: %v", err)
	}
	if conn.Port != 22 {
		t.Fatalf("默认 SSH 端口应归一化为 22: %+v", conn)
	}
	if err := db.Create(conn).Error; err != nil {
		t.Fatalf("create conn: %v", err)
	}
	conn2 := &SshConnection{Name: "c2", Host: "10.0.0.2", Username: "u", AuthType: AuthTypeKey, PrivateKey: "k"}
	if err := ValidateSshConnForUpdate(conn2); err != nil {
		t.Fatalf("ValidateSshConnForUpdate: %v", err)
	}
	if err := db.Create(conn2).Error; err != nil {
		t.Fatalf("create conn2: %v", err)
	}
	if conns, err := FindAllSshConns(context.Background()); err != nil || len(conns) != 2 || conns[0].ID != conn.ID || conns[1].ID != conn2.ID {
		t.Fatalf("FindAllSshConns 排序不正确: %+v err=%v", conns, err)
	}
	if ok, err := SshConnExists(context.Background(), conn.ID); err != nil || !ok {
		t.Fatalf("已存在连接 SshConnExists 应为 true: ok=%v err=%v", ok, err)
	}
	if got, err := FindSshConnByID(context.Background(), conn.ID); err != nil || got.Name != "c1" {
		t.Fatalf("FindSshConnByID 不正确: %+v err=%v", got, err)
	}
	if err := GuardSshConnDeletion(conn2); err != nil {
		t.Fatalf("无规则引用时 GuardSshConnDeletion 应通过: %v", err)
	}

	port1, port2, port3 := freeTCPPort(t), freeTCPPort(t), freeTCPPort(t)
	r1 := pfSaveRule(t, db, PortForwarding{
		Name: "r1", Direction: DirectionDirect, BindAddress: "127.0.0.1", Port: port1,
		TargetHost: "127.0.0.1", TargetPort: 80, SshConnectionId: conn.ID, SortOrder: 2,
		Status: true, Source: "svcreg:nodeA",
	})
	r2 := pfSaveRule(t, db, PortForwarding{
		Name: "r2", Direction: DirectionDirect, BindAddress: "127.0.0.1", Port: port2,
		TargetHost: "127.0.0.1", TargetPort: 80, SortOrder: 1, Status: false, Source: "svcreg:nodeA",
	})
	r3 := pfSaveRule(t, db, PortForwarding{
		Name: "r3", Direction: DirectionDirect, BindAddress: "127.0.0.1", Port: port3,
		TargetHost: "127.0.0.1", TargetPort: 80, SortOrder: 0, Status: true, Source: "manual",
	})

	if count, err := CountPortForwardingsByConn(context.Background(), conn.ID); err != nil || count != 1 {
		t.Fatalf("CountPortForwardingsByConn = %d, err=%v, want 1", count, err)
	}
	if err := GuardSshConnDeletion(conn); err == nil || !strings.Contains(err.Error(), "1 条") {
		t.Fatalf("被引用连接删除应报错，得到 %v", err)
	}
	enabled, err := FindEnabledPortForwardings(context.Background())
	if err != nil || len(enabled) != 2 || enabled[0].ID != r3.ID || enabled[1].ID != r1.ID {
		t.Fatalf("FindEnabledPortForwardings 排序/过滤不正确: %+v err=%v", enabled, err)
	}
	bySource, err := FindPortForwardingsBySource(context.Background(), "svcreg:nodeA")
	if err != nil || len(bySource) != 2 || bySource[0].ID != r1.ID || bySource[1].ID != r2.ID {
		t.Fatalf("FindPortForwardingsBySource 不正确: %+v err=%v", bySource, err)
	}
	if got, err := FindPortForwardingByID(context.Background(), r2.ID); err != nil || got.Name != "r2" {
		t.Fatalf("FindPortForwardingByID 不正确: %+v err=%v", got, err)
	}
	r2.Status = true
	if err := SavePortForwarding(context.Background(), r2); err != nil {
		t.Fatalf("SavePortForwarding: %v", err)
	}
	if got, err := FindPortForwardingByID(context.Background(), r2.ID); err != nil || !got.Status {
		t.Fatalf("SavePortForwarding 未生效: %+v err=%v", got, err)
	}
	if err := DeletePortForwarding(context.Background(), r3); err != nil {
		t.Fatalf("DeletePortForwarding: %v", err)
	}
	if _, err := FindPortForwardingByID(context.Background(), r3.ID); !errors.Is(err, ErrRuleNotFound) {
		t.Fatalf("删除后应查不到规则，得到 %v", err)
	}
}

func TestValidatePortForwardAndUpdateGuard(t *testing.T) {
	db := testutil.NewTestDB(t, &SshConnection{}, &PortForwarding{})
	conn := pfSaveConn(t, db, SshConnection{Name: "c", Host: "10.0.0.1", Username: "u", Password: "p"})

	badDir := &PortForwarding{Direction: "bogus"}
	if err := ValidatePortForward(badDir); !errors.Is(err, ErrInvalidRule) {
		t.Fatalf("非法方向应返回 ErrInvalidRule，得到 %v", err)
	}
	badFields := &PortForwarding{Direction: DirectionDirect, Port: 0, TargetHost: "h", TargetPort: 80}
	if err := ValidatePortForward(badFields); err == nil || errors.Is(err, ErrInvalidRule) {
		t.Fatalf("字段校验失败应返回普通错误，得到 %v", err)
	}

	directPort := freeTCPPort(t)
	direct := &PortForwarding{Direction: DirectionDirect, Port: directPort, TargetHost: "10.0.0.2", TargetPort: 80}
	if err := PreparePortForwardForCreate(direct); err != nil {
		t.Fatalf("PreparePortForwardForCreate direct: %v", err)
	}
	wantName := "[D] 0.0.0.0:" + itoaPort(directPort) + " → 10.0.0.2:80"
	if direct.Status || direct.Source != SourceManual || direct.BindAddress != DefaultDirectBindAddress || direct.Name != wantName {
		t.Fatalf("PreparePortForwardForCreate 结果不正确: %+v wantName=%q", direct, wantName)
	}
	explicit := &PortForwarding{
		Name: "keep-name", Direction: DirectionDirect, Status: true, Source: "svcreg:x",
		Port: freeTCPPort(t), TargetHost: "h", TargetPort: 80,
	}
	if err := PreparePortForwardForCreate(explicit); err != nil {
		t.Fatalf("PreparePortForwardForCreate explicit: %v", err)
	}
	if explicit.Name != "keep-name" || explicit.Status || explicit.Source != SourceManual {
		t.Fatalf("显式名称应保留且状态/来源应被覆盖: %+v", explicit)
	}

	localNoConn := &PortForwarding{Direction: DirectionLocal, Port: freeTCPPort(t), TargetHost: "h", TargetPort: 80}
	if err := ValidatePortForward(localNoConn); err == nil || !strings.Contains(err.Error(), "请选择 SSH 连接") {
		t.Fatalf("local 缺连接应报错，得到 %v", err)
	}
	localMissing := &PortForwarding{
		Direction: DirectionLocal, Port: freeTCPPort(t), TargetHost: "h", TargetPort: 80, SshConnectionId: 999999,
	}
	if err := ValidatePortForward(localMissing); err == nil || !strings.Contains(err.Error(), "SSH 连接不存在") {
		t.Fatalf("SSH 连接不存在应报错，得到 %v", err)
	}
	local := &PortForwarding{
		Direction: DirectionLocal, Port: freeTCPPort(t), TargetHost: "h", TargetPort: 80, SshConnectionId: conn.ID,
	}
	if err := ValidatePortForward(local); err != nil {
		t.Fatalf("local 校验: %v", err)
	}
	if !strings.HasPrefix(local.Name, "[L] ") {
		t.Fatalf("local 默认名称不正确: %q", local.Name)
	}
	remote := &PortForwarding{
		Direction: DirectionRemote, Port: freeTCPPort(t), TargetHost: "h", TargetPort: 80, SshConnectionId: conn.ID,
	}
	if err := ValidatePortForward(remote); err != nil {
		t.Fatalf("remote 校验: %v", err)
	}
	if !strings.HasPrefix(remote.Name, "[R] 127.0.0.1:") {
		t.Fatalf("remote 默认名称不正确: %q", remote.Name)
	}

	// 更新守卫：legacy 运行中拒绝；daemon 模式跳过运行检查
	pf := swapGlobalPortForwarder(t)
	oldDaemon := daemon.GlobalClient
	defer func() { daemon.GlobalClient = oldDaemon }()
	daemon.GlobalClient = nil

	runningPort := freeTCPPort(t)
	runningRule := &PortForwarding{
		BaseModel: crud.BaseModel{ID: 91}, Name: "running", Direction: DirectionDirect,
		BindAddress: "127.0.0.1", Port: runningPort, TargetHost: "127.0.0.1", TargetPort: 80,
	}
	if err := pf.AddForward(context.Background(), runningRule, nil, nil); err != nil {
		t.Fatalf("AddForward: %v", err)
	}
	if err := GuardPortForwardUpdate(runningRule); err == nil || !strings.Contains(err.Error(), "正在运行") {
		t.Fatalf("运行中规则更新应被拒绝，得到 %v", err)
	}
	stoppedRule := &PortForwarding{
		BaseModel: crud.BaseModel{ID: 92}, Direction: DirectionDirect,
		Port: freeTCPPort(t), TargetHost: "h", TargetPort: 80,
	}
	if err := GuardPortForwardUpdate(stoppedRule); err != nil {
		t.Fatalf("未运行规则更新应通过校验: %v", err)
	}

	// 删除回调：legacy 运行中停止转发
	if err := StopPortForwardOnDelete(runningRule); err != nil {
		t.Fatalf("StopPortForwardOnDelete legacy: %v", err)
	}
	if running, _ := pf.Status(runningRule.ID); running {
		t.Fatalf("删除回调后转发应停止")
	}
	// 未运行规则删除回调为空操作
	if err := StopPortForwardOnDelete(stoppedRule); err != nil {
		t.Fatalf("StopPortForwardOnDelete stopped: %v", err)
	}

	fake := &fakeDaemonClient{}
	daemon.GlobalClient = fake
	if !useDaemon() {
		t.Fatalf("注入 daemon 客户端后 useDaemon 应为 true")
	}
	if err := GuardPortForwardUpdate(runningRule); err != nil {
		t.Fatalf("daemon 模式应跳过运行中检查: %v", err)
	}
	if err := StopPortForwardOnDelete(runningRule); err != nil {
		t.Fatalf("StopPortForwardOnDelete daemon: %v", err)
	}
	if fake.syncCalls == 0 {
		t.Fatalf("daemon 删除回调应触发 DoSync")
	}
}

func itoaPort(p int) string {
	if p == 0 {
		return "0"
	}
	var digits []byte
	for p > 0 {
		digits = append([]byte{byte('0' + p%10)}, digits...)
		p /= 10
	}
	return string(digits)
}

func TestSetForwardStatusLegacyAndDaemon(t *testing.T) {
	db := testutil.NewTestDB(t, &SshConnection{}, &PortForwarding{})
	swapGlobalPortForwarder(t)
	oldDaemon := daemon.GlobalClient
	defer func() { daemon.GlobalClient = oldDaemon }()
	daemon.GlobalClient = nil

	if _, err := SetForwardStatus(context.Background(), 999999, true); !errors.Is(err, ErrRuleNotFound) {
		t.Fatalf("不存在规则应返回 ErrRuleNotFound，得到 %v", err)
	}
	badRule := pfSaveRule(t, db, PortForwarding{
		Name: "bad", Direction: "bogus", Port: freeTCPPort(t), TargetHost: "h", TargetPort: 80,
	})
	if _, err := SetForwardStatus(context.Background(), badRule.ID, true); !errors.Is(err, ErrInvalidRule) {
		t.Fatalf("非法方向应返回 ErrInvalidRule，得到 %v", err)
	}

	legacyRule := pfSaveRule(t, db, PortForwarding{
		Name: "legacy", Direction: DirectionDirect, BindAddress: "127.0.0.1",
		Port: freeTCPPort(t), TargetHost: "127.0.0.1", TargetPort: 80,
	})
	if _, err := SetForwardStatus(context.Background(), legacyRule.ID, false); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("未运行停止应返回 ErrNotRunning，得到 %v", err)
	}
	resp, err := SetForwardStatus(context.Background(), legacyRule.ID, true)
	if err != nil {
		t.Fatalf("legacy 启动: %v", err)
	}
	if !resp.Status || !resp.Running {
		t.Fatalf("legacy 启动响应不正确: %+v", resp)
	}
	if _, err := SetForwardStatus(context.Background(), legacyRule.ID, true); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("重复启动应返回 ErrAlreadyRunning，得到 %v", err)
	}
	stopResp, err := SetForwardStatus(context.Background(), legacyRule.ID, false)
	if err != nil {
		t.Fatalf("legacy 停止: %v", err)
	}
	if stopResp.Status || stopResp.Running {
		t.Fatalf("legacy 停止响应不正确: %+v", stopResp)
	}
	if _, err := SetForwardStatus(context.Background(), legacyRule.ID, false); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("重复停止应返回 ErrNotRunning，得到 %v", err)
	}
	localRule := pfSaveRule(t, db, PortForwarding{
		Name: "local-missing-conn", Direction: DirectionLocal, Port: freeTCPPort(t),
		TargetHost: "h", TargetPort: 80, SshConnectionId: 999999,
	})
	if _, err := SetForwardStatus(context.Background(), localRule.ID, true); !errors.Is(err, ErrConnRequired) {
		t.Fatalf("legacy local 缺连接应返回 ErrConnRequired，得到 %v", err)
	}

	// daemon 模式
	fake := &fakeDaemonClient{}
	daemon.GlobalClient = fake

	legacyRule.Status = false
	if err := db.Save(legacyRule).Error; err != nil {
		t.Fatalf("reset status: %v", err)
	}
	fake.syncResp = daemon.SyncResponse{Accepted: 1}
	fake.statusResp = daemon.StatusResponse{Rules: []daemon.RuleStatus{
		{RuleID: legacyRule.ID, Running: true, SSHReconnectCount: 2, StartedAt: 123},
	}}
	dResp, err := SetForwardStatus(context.Background(), legacyRule.ID, true)
	if err != nil {
		t.Fatalf("daemon 启动: %v", err)
	}
	if !dResp.Status || !dResp.Running || dResp.SSHReconnectCount != 2 || dResp.StartedAt != 123 {
		t.Fatalf("daemon 启动响应不正确: %+v", dResp)
	}
	if fake.syncCalls == 0 {
		t.Fatalf("daemon 启动应触发 sync")
	}
	var synced bool
	for _, r := range fake.lastSyncReq.Rules {
		if r.ID == legacyRule.ID {
			synced = true
		}
	}
	if !synced {
		t.Fatalf("Sync 请求应包含启用后的规则: %+v", fake.lastSyncReq.Rules)
	}
	var reloaded PortForwarding
	if err := db.First(&reloaded, legacyRule.ID).Error; err != nil || !reloaded.Status {
		t.Fatalf("daemon 启动后 DB 状态应为 true: %+v err=%v", reloaded, err)
	}

	// daemon local 缺连接
	fake.statusResp = daemon.StatusResponse{}
	if _, err := SetForwardStatus(context.Background(), localRule.ID, true); !errors.Is(err, ErrConnRequired) {
		t.Fatalf("daemon local 缺连接应返回 ErrConnRequired，得到 %v", err)
	}

	// daemon sync skipped 明确原因
	skipRule := pfSaveRule(t, db, PortForwarding{
		Name: "skip", Direction: DirectionDirect, BindAddress: "127.0.0.1",
		Port: freeTCPPort(t), TargetHost: "127.0.0.1", TargetPort: 80,
	})
	fake.syncResp = daemon.SyncResponse{Skipped: []daemon.SkippedRule{{RuleID: skipRule.ID, Reason: "端口占用"}}}
	failResp, err := SetForwardStatus(context.Background(), skipRule.ID, true)
	if err == nil || !strings.Contains(err.Error(), "daemon 启动失败: 端口占用") {
		t.Fatalf("daemon skipped 错误信息不正确: err=%v", err)
	}
	if failResp == nil || failResp.Status || failResp.Running {
		t.Fatalf("daemon 启动失败响应不正确: %+v", failResp)
	}
	var skipReload PortForwarding
	if err := db.First(&skipReload, skipRule.ID).Error; err != nil || skipReload.Status {
		t.Fatalf("daemon 启动失败后 DB 状态应回滚 false: %+v err=%v", skipReload, err)
	}

	// daemon 无响应（reason 为空）
	noRespRule := pfSaveRule(t, db, PortForwarding{
		Name: "noresp", Direction: DirectionDirect, BindAddress: "127.0.0.1",
		Port: freeTCPPort(t), TargetHost: "127.0.0.1", TargetPort: 80,
	})
	fake.syncResp = daemon.SyncResponse{}
	fake.statusResp = daemon.StatusResponse{}
	failResp2, err := SetForwardStatus(context.Background(), noRespRule.ID, true)
	if err == nil || !strings.Contains(err.Error(), "daemon 未响应") {
		t.Fatalf("daemon 无响应错误信息不正确: err=%v", err)
	}
	if failResp2 == nil || failResp2.Status {
		t.Fatalf("daemon 无响应响应不正确: %+v", failResp2)
	}

	// daemon 停止
	stopRule := pfSaveRule(t, db, PortForwarding{
		Name: "stop", Direction: DirectionDirect, BindAddress: "127.0.0.1",
		Port: freeTCPPort(t), TargetHost: "127.0.0.1", TargetPort: 80, Status: true,
	})
	fake.syncResp = daemon.SyncResponse{}
	fake.statusResp = daemon.StatusResponse{Rules: []daemon.RuleStatus{{RuleID: stopRule.ID, Running: false}}}
	stopResp2, err := SetForwardStatus(context.Background(), stopRule.ID, false)
	if err != nil {
		t.Fatalf("daemon 停止: %v", err)
	}
	if stopResp2.Status || stopResp2.Running {
		t.Fatalf("daemon 停止响应不正确: %+v", stopResp2)
	}
}

func TestPortfwdResponsesRunningStatusAndPrune(t *testing.T) {
	db := testutil.NewTestDB(t, &SshConnection{}, &PortForwarding{})

	pf := swapGlobalPortForwarder(t)
	oldDaemon := daemon.GlobalClient
	defer func() { daemon.GlobalClient = oldDaemon }()
	daemon.GlobalClient = nil

	runningPort := freeTCPPort(t)
	runningRule := &PortForwarding{
		BaseModel: crud.BaseModel{ID: 50}, Name: "running", Direction: DirectionDirect,
		BindAddress: "127.0.0.1", Port: runningPort, TargetHost: "127.0.0.1", TargetPort: 80,
	}
	if err := pf.AddForward(context.Background(), runningRule, nil, nil); err != nil {
		t.Fatalf("AddForward: %v", err)
	}
	stoppedRule := &PortForwarding{
		BaseModel: crud.BaseModel{ID: 51}, Name: "stopped", Direction: "",
		Port: freeTCPPort(t), TargetHost: "h", TargetPort: 80,
	}
	raw := PortForwardingsToResponse([]*PortForwarding{runningRule, stoppedRule})
	rows, ok := raw.([]PortForwardingResponse)
	if !ok || len(rows) != 2 {
		t.Fatalf("PortForwardingsToResponse 返回类型/数量不正确: %T %+v", raw, raw)
	}
	if !rows[0].Running || rows[0].LastError != "" {
		t.Fatalf("运行中规则响应不正确: %+v", rows[0])
	}
	if rows[1].Running || rows[1].Direction != DirectionLocal || rows[1].BindAddress != DefaultLocalBindAddress {
		t.Fatalf("未运行规则应被 normalize 且 running=false: %+v", rows[1])
	}

	if running, lastErr, rc, at := runningStatus(50); !running || lastErr != "" || rc != 0 || at != 0 {
		t.Fatalf("legacy runningStatus 运行中不正确: %v %q %d %d", running, lastErr, rc, at)
	}
	if running, _, _, _ := runningStatus(999); running {
		t.Fatalf("legacy 未运行规则 runningStatus 应为 false")
	}

	// Prune legacy：保留 keep，停止并删除 drop（运行中分支）
	keepPort := freeTCPPort(t)
	keepRule := pfSaveRule(t, db, PortForwarding{
		Name: "keep", Direction: DirectionDirect, BindAddress: "127.0.0.1",
		Port: keepPort, TargetHost: "127.0.0.1", TargetPort: 80, Source: "svcreg:nodeA", Status: true,
	})
	dropPort := freeTCPPort(t)
	dropRule := pfSaveRule(t, db, PortForwarding{
		Name: "drop", Direction: DirectionDirect, BindAddress: "127.0.0.1",
		Port: dropPort, TargetHost: "127.0.0.1", TargetPort: 80, Source: "svcreg:nodeA", Status: true,
	})
	if err := pf.AddForward(context.Background(), dropRule, nil, nil); err != nil {
		t.Fatalf("AddForward drop: %v", err)
	}
	if removed, err := PruneAutoForwards(context.Background(), "manual", []string{"keep"}); err != nil || removed != 0 {
		t.Fatalf("非 svcreg 来源不应清理: removed=%d err=%v", removed, err)
	}
	removed, err := PruneAutoForwards(context.Background(), "svcreg:nodeA", []string{"keep"})
	if err != nil || removed != 1 {
		t.Fatalf("legacy PruneAutoForwards = %d, err=%v, want 1", removed, err)
	}
	if _, err := FindPortForwardingByID(context.Background(), dropRule.ID); !errors.Is(err, ErrRuleNotFound) {
		t.Fatalf("drop 规则应被删除，得到 %v", err)
	}
	if _, err := FindPortForwardingByID(context.Background(), keepRule.ID); err != nil {
		t.Fatalf("keep 规则应保留: %v", err)
	}
	if running, _ := pf.Status(dropRule.ID); running {
		t.Fatalf("待清理的运行中规则应已停止")
	}

	// daemon 模式
	fake := &fakeDaemonClient{
		statusResp: daemon.StatusResponse{Rules: []daemon.RuleStatus{
			{RuleID: 60, Running: true, LastError: "e", SSHReconnectCount: 4, StartedAt: 77},
		}},
		syncResp: daemon.SyncResponse{},
	}
	daemon.GlobalClient = fake
	if running, lastErr, rc, at := runningStatus(60); !running || lastErr != "e" || rc != 4 || at != 77 {
		t.Fatalf("daemon runningStatus 命中不正确: %v %q %d %d", running, lastErr, rc, at)
	}
	if running, lastErr, rc, at := runningStatus(61); running || lastErr != "" || rc != 0 || at != 0 {
		t.Fatalf("daemon runningStatus 未命中应返回零值")
	}
	rowsAny := PortForwardingsToResponse([]*PortForwarding{
		{BaseModel: crud.BaseModel{ID: 60}, Name: "r60", Direction: DirectionDirect, Port: 1, TargetHost: "h", TargetPort: 1},
		{BaseModel: crud.BaseModel{ID: 61}, Name: "r61", Direction: DirectionDirect, Port: 2, TargetHost: "h", TargetPort: 2},
	})
	rows = rowsAny.([]PortForwardingResponse)
	if !rows[0].Running || rows[0].LastError != "e" || rows[0].SSHReconnectCount != 4 || rows[0].StartedAt != 77 {
		t.Fatalf("daemon 响应映射不正确: %+v", rows[0])
	}
	if rows[1].Running || rows[1].LastError != "" {
		t.Fatalf("daemon 未返回规则应为零运行态: %+v", rows[1])
	}
	fake.statusErr = errors.New("boom")
	rowsAny = PortForwardingsToResponse([]*PortForwarding{
		{BaseModel: crud.BaseModel{ID: 60}, Direction: DirectionDirect, Port: 1, TargetHost: "h", TargetPort: 1},
	})
	rows = rowsAny.([]PortForwardingResponse)
	if !strings.Contains(rows[0].LastError, "daemon 状态获取失败") {
		t.Fatalf("daemon 不可达应回写错误: %+v", rows[0])
	}
	if running, lastErr, _, _ := runningStatus(60); running || lastErr != "" {
		t.Fatalf("daemon Status 失败时 runningStatus 应返回零值: %v %q", running, lastErr)
	}
	fake.statusErr = nil

	// Prune daemon
	keep2 := pfSaveRule(t, db, PortForwarding{
		Name: "keep2", Direction: DirectionDirect, BindAddress: "127.0.0.1",
		Port: freeTCPPort(t), TargetHost: "127.0.0.1", TargetPort: 80, Source: "svcreg:nodeB", Status: true,
	})
	drop2 := pfSaveRule(t, db, PortForwarding{
		Name: "drop2", Direction: DirectionDirect, BindAddress: "127.0.0.1",
		Port: freeTCPPort(t), TargetHost: "127.0.0.1", TargetPort: 80, Source: "svcreg:nodeB", Status: true,
	})
	beforeSync := fake.syncCalls
	removed, err = PruneAutoForwards(context.Background(), "svcreg:nodeB", []string{"keep2"})
	if err != nil || removed != 1 {
		t.Fatalf("daemon PruneAutoForwards = %d, err=%v, want 1", removed, err)
	}
	if _, err := FindPortForwardingByID(context.Background(), drop2.ID); !errors.Is(err, ErrRuleNotFound) {
		t.Fatalf("daemon drop2 应被删除，得到 %v", err)
	}
	var kept2 PortForwarding
	if err := db.First(&kept2, keep2.ID).Error; err != nil || !kept2.Status {
		t.Fatalf("daemon keep2 应保留且状态不变: %+v err=%v", kept2, err)
	}
	if fake.syncCalls <= beforeSync {
		t.Fatalf("daemon 清理后应触发 DoSync")
	}
}

func TestSelfHealForwardsAndEvictReconnectOffs(t *testing.T) {
	db := testutil.NewTestDB(t, &SshConnection{}, &PortForwarding{})
	pf := swapGlobalPortForwarder(t)
	oldDaemon := daemon.GlobalClient
	defer func() { daemon.GlobalClient = oldDaemon }()
	daemon.GlobalClient = nil

	enabled := pfSaveRule(t, db, PortForwarding{
		Name: "enabled", Direction: DirectionDirect, BindAddress: "127.0.0.1",
		Port: freeTCPPort(t), TargetHost: "127.0.0.1", TargetPort: 80, Status: true,
	})
	disabled := pfSaveRule(t, db, PortForwarding{
		Name: "disabled", Direction: DirectionDirect, BindAddress: "127.0.0.1",
		Port: freeTCPPort(t), TargetHost: "127.0.0.1", TargetPort: 80, Status: false,
	})
	missingConn := pfSaveRule(t, db, PortForwarding{
		Name: "missing-conn", Direction: DirectionLocal, Port: freeTCPPort(t),
		TargetHost: "h", TargetPort: 80, Status: true, SshConnectionId: 999999,
	})

	SelfHealForwards(context.Background())
	if running, _ := pf.Status(enabled.ID); !running {
		t.Fatalf("自愈应拉起 enabled direct 规则")
	}
	if running, _ := pf.Status(disabled.ID); running {
		t.Fatalf("disabled 规则不应被自愈拉起")
	}
	if running, _ := pf.Status(missingConn.ID); running {
		t.Fatalf("缺少 SSH 连接的规则不应被自愈拉起")
	}
	// 再次自愈：已运行的跳过，不新增任务
	SelfHealForwards(context.Background())
	if got := len(pf.ListForwards()); got != 1 {
		t.Fatalf("重复自愈不应重复添加，当前任务数 %d", got)
	}

	// EvictReconnectOffs：仅清理 reconnectOff=true 的任务
	zombie := &PortForwarding{
		BaseModel: crud.BaseModel{ID: 888}, Name: "zombie", Direction: DirectionDirect,
		BindAddress: "127.0.0.1", Port: freeTCPPort(t), TargetHost: "127.0.0.1", TargetPort: 80,
	}
	if err := pf.AddForward(context.Background(), zombie, nil, nil); err != nil {
		t.Fatalf("AddForward zombie: %v", err)
	}
	pf.mu.RLock()
	task := pf.forwards[zombie.ID]
	keepTask := pf.forwards[enabled.ID]
	pf.mu.RUnlock()
	if task == nil || keepTask == nil {
		t.Fatalf("读取转发任务失败")
	}
	task.clientMu.Lock()
	task.reconnectOff = true
	task.clientMu.Unlock()
	keepTask.clientMu.Lock()
	keepTask.reconnectOff = false
	keepTask.clientMu.Unlock()

	zombies := pf.EvictReconnectOffs()
	if len(zombies) != 1 || zombies[0] != zombie.ID {
		t.Fatalf("EvictReconnectOffs 应只返回 zombie，得到 %+v", zombies)
	}
	if running, _ := pf.Status(zombie.ID); running {
		t.Fatalf("zombie 清理后应停止")
	}
	if running, _ := pf.Status(enabled.ID); !running {
		t.Fatalf("正常任务不应被误清理")
	}
}

func TestAddForwardListenFailure(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("occupy port: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	pf := NewPortForwarder()
	defer pf.StopAll()
	rule := &PortForwarding{
		BaseModel: crud.BaseModel{ID: 700}, Name: "occupied", Direction: DirectionDirect,
		BindAddress: "127.0.0.1", Port: port, TargetHost: "127.0.0.1", TargetPort: 80,
	}
	if err := pf.AddForward(context.Background(), rule, nil, nil); err == nil || !strings.Contains(err.Error(), "监听本机端口") {
		t.Fatalf("端口被占用应返回监听失败，得到 %v", err)
	}
	if running, _ := pf.Status(rule.ID); running {
		t.Fatalf("启动失败不应登记任务")
	}
	if got := ServiceRegistrySource("node"); got != "svcreg:node" {
		t.Fatalf("ServiceRegistrySource 不正确: %q", got)
	}
}
