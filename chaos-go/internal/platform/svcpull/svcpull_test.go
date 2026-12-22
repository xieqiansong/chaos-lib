package svcpull

import (
	"strings"
	"testing"

	"chaos-go/internal/domain/portfwd"
	"chaos-go/internal/framework/testutil"
)

func TestSvcpullResolveHelpers(t *testing.T) {
	if got := ResolveTargetHost("prov", "explicit.host", "prov"); got != "explicit.host" {
		t.Fatalf("forwardHost 应优先: %q", got)
	}
	if got := ResolveTargetHost("prov", "", "prov"); got != "localhost" {
		t.Fatalf("本机服务应解析为 localhost: %q", got)
	}
	if got := ResolveTargetHost("prov.lan", "", "other"); got != "prov.lan" {
		t.Fatalf("其他节点应解析为 provider_node: %q", got)
	}

	if normalizeExposeMode(" REMOTE ") != "remote" || normalizeExposeMode("") != "local" || normalizeExposeMode("bogus") != "local" {
		t.Fatalf("normalizeExposeMode 不正确")
	}
	if directionForMode("remote") != portfwd.DirectionRemote || directionForMode("local") != portfwd.DirectionLocal {
		t.Fatalf("directionForMode 不正确")
	}
	if bindAddressForMode(portfwd.DirectionRemote) != portfwd.DefaultRemoteBindAddress ||
		bindAddressForMode(portfwd.DirectionDirect) != portfwd.DefaultDirectBindAddress ||
		bindAddressForMode(portfwd.DirectionLocal) != portfwd.DefaultLocalBindAddress {
		t.Fatalf("bindAddressForMode 不正确")
	}

	conn := &portfwd.SshConnection{Name: "win11-lan", Host: "192.168.1.20"}
	if !sshConnMatchesProvider(conn, "win11") {
		t.Fatalf("Name 子串应匹配")
	}
	if !hostnameMatchesProvider("host.lan", "host.lan") || !hostnameMatchesProvider("a.lan", "a") {
		t.Fatalf("hostnameMatchesProvider 应支持去 .lan")
	}
	if hostnameMatchesProvider("", "x") || hostnameMatchesProvider("x", "") {
		t.Fatalf("空参数不应匹配")
	}
	if !isLikelyJumper(&portfwd.SshConnection{Name: "foo", Host: "192.168.1.1"}) ||
		!isLikelyJumper(&portfwd.SshConnection{Name: "foo", Host: "172.20.1.1"}) ||
		!isLikelyJumper(&portfwd.SshConnection{Name: "foo.lan", Host: "8.8.8.8"}) {
		t.Fatalf("跳板判定不正确")
	}
	if isLikelyJumper(&portfwd.SshConnection{Name: "prod", Host: "203.0.113.5"}) {
		t.Fatalf("公网普通主机不应判为跳板")
	}

	if !shouldAdoptRegistrySource(&portfwd.PortForwarding{Source: ""}) ||
		!shouldAdoptRegistrySource(&portfwd.PortForwarding{Source: "svcreg:node"}) ||
		!shouldAdoptRegistrySource(&portfwd.PortForwarding{Source: "manual", Remark: "[自动] x"}) {
		t.Fatalf("可认领来源判断不正确")
	}
	if shouldAdoptRegistrySource(&portfwd.PortForwarding{Source: "manual", Remark: "手动创建"}) {
		t.Fatalf("手动规则不应被认领")
	}
}

func TestSvcpullHandleActiveAndDisabled(t *testing.T) {
	testutil.NewTestDB(t, &portfwd.PortForwarding{})
	source := portfwd.ServiceRegistrySource("pub-node")

	entry := &svcEntry{
		ServiceKey:   "svc-sync",
		ServiceName:  "同步服务",
		UnifiedPort:  20001,
		ProviderNode: "svc-host",
		InternalPort: 8000,
		ExposeMode:   "local",
		Status:       1,
	}

	handleActive(entry, 42, source)
	rule, found := findForwardByName("svc-sync")
	if !found {
		t.Fatalf("handleActive 应创建转发规则")
	}
	if rule.Direction != portfwd.DirectionLocal || rule.Port != 20001 || rule.TargetPort != 8000 ||
		rule.TargetHost != "svc-host" || rule.SshConnectionId != 42 || rule.Status ||
		rule.Source != source || !strings.HasPrefix(rule.Remark, "[自动]") {
		t.Fatalf("创建字段不正确: %+v", rule)
	}

	// 更新字段；保持 Status（用户意图）
	rule.Status = false
	if err := saveForward(rule); err != nil {
		t.Fatal(err)
	}
	entry.UnifiedPort = 20002
	entry.InternalPort = 8001
	handleActive(entry, 43, source)
	updated, _ := findForwardByName("svc-sync")
	if updated.Port != 20002 || updated.TargetPort != 8001 || updated.SshConnectionId != 43 || updated.Status {
		t.Fatalf("更新字段不正确: %+v", updated)
	}

	// 手动规则不认领来源
	manual := &portfwd.PortForwarding{
		Name: "svc-manual", Direction: portfwd.DirectionLocal, BindAddress: "127.0.0.1",
		Port: 20100, TargetHost: "old-host", TargetPort: 8000, Status: false,
		Source: "manual", Remark: "手动",
	}
	if err := createForward(manual); err != nil {
		t.Fatal(err)
	}
	manualEntry := &svcEntry{
		ServiceKey: "svc-manual", ServiceName: "手动同名", UnifiedPort: 20101,
		ProviderNode: "new-host", InternalPort: 8100, ExposeMode: "local", Status: 1,
	}
	handleActive(manualEntry, 44, source)
	gotManual, _ := findForwardByName("svc-manual")
	if gotManual.Source != "manual" || gotManual.Port != 20101 || gotManual.TargetHost != "new-host" {
		t.Fatalf("手动规则处理不正确: %+v", gotManual)
	}

	// status=0 → 禁用
	gotManual.Status = true
	if err := saveForward(gotManual); err != nil {
		t.Fatal(err)
	}
	handleDisabled(&svcEntry{ServiceKey: "svc-manual"})
	disabled, _ := findForwardByName("svc-manual")
	if disabled.Status {
		t.Fatalf("handleDisabled 应将 status 置为 false")
	}
	// 不存在的规则静默跳过
	handleDisabled(&svcEntry{ServiceKey: "not-exist"})
}
