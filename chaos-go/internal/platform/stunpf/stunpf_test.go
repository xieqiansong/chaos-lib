package stunpf

import (
	"strings"
	"testing"

	"chaos-go/internal/domain/portfwd"
	"chaos-go/internal/framework/testutil"
)

func TestHandleEntryCreateAndUpdate(t *testing.T) {
	db := testutil.NewTestDB(t, &portfwd.PortForwarding{})

	// 缺少公网或内网字段 → 跳过
	handleEntry(&stunEntry{Name: "bad-public", TargetHost: "192.168.1.2", TargetPort: "8080"})
	handleEntry(&stunEntry{Name: "bad-target", PublicHost: "1.2.3.4", PublicPort: "9090"})
	if _, found := findForwardByName("bad-public"); found {
		t.Fatalf("缺少公网字段不应创建规则")
	}
	if _, found := findForwardByName("bad-target"); found {
		t.Fatalf("缺少内网目标不应创建规则")
	}

	handleEntry(&stunEntry{
		Name: "stun-a", TargetHost: "192.168.1.2", TargetPort: "8080",
		PublicHost: "1.2.3.4", PublicPort: "9090",
	})
	rule, found := findForwardByName("stun-a")
	if !found {
		t.Fatalf("handleEntry 应创建规则")
	}
	if rule.Direction != portfwd.DirectionDirect || rule.Port != 8080 ||
		rule.BindAddress != portfwd.DefaultDirectBindAddress ||
		rule.TargetHost != "1.2.3.4" || rule.TargetPort != 9090 ||
		rule.Status || rule.Source != portfwd.SourceStun ||
		!strings.HasPrefix(rule.Remark, "[STUN]") {
		t.Fatalf("创建字段不正确: %+v", rule)
	}

	// 更新现有规则的内网端口与公网目标
	handleEntry(&stunEntry{
		Name: "stun-a", TargetHost: "192.168.1.9", TargetPort: "8081",
		PublicHost: "1.2.3.5", PublicPort: "9091",
	})
	updated, _ := findForwardByName("stun-a")
	if updated.Port != 8081 || updated.TargetHost != "1.2.3.5" || updated.TargetPort != 9091 || updated.Status {
		t.Fatalf("更新字段不正确: %+v", updated)
	}

	// 同名的非 direct 规则不做修改
	local := &portfwd.PortForwarding{
		Name: "stun-local", Direction: portfwd.DirectionLocal, Port: 21000,
		TargetHost: "old-host", TargetPort: 8000, Source: portfwd.SourceManual,
	}
	if err := db.Create(local).Error; err != nil {
		t.Fatal(err)
	}
	handleEntry(&stunEntry{
		Name: "stun-local", TargetHost: "192.168.1.2", TargetPort: "21001",
		PublicHost: "1.2.3.4", PublicPort: "9090",
	})
	after, _ := findForwardByName("stun-local")
	if after.Direction != portfwd.DirectionLocal || after.Port != 21000 || after.TargetHost != "old-host" {
		t.Fatalf("非 direct 规则不应被修改: %+v", after)
	}

	// 本机自己发布的规则清理
	if err := db.Create(&portfwd.PortForwarding{
		Name: "stun-self", Direction: portfwd.DirectionDirect, Port: 22000,
		TargetHost: "1.2.3.4", TargetPort: 9090, Source: portfwd.SourceStun,
	}).Error; err != nil {
		t.Fatal(err)
	}
	removeSelfStunForward("stun-self")
	if _, found := findForwardByName("stun-self"); found {
		t.Fatalf("removeSelfStunForward 应删除本机 STUN 规则")
	}
}

func TestAdoptLegacyStunRules(t *testing.T) {
	db := testutil.NewTestDB(t, &portfwd.PortForwarding{})

	rows := []portfwd.PortForwarding{
		{Name: "old-stun", Direction: portfwd.DirectionDirect, Port: 23001, Remark: "[STUN] old", Source: portfwd.SourceManual},
		{Name: "stun.by-name", Direction: portfwd.DirectionDirect, Port: 23002, Remark: "", Source: portfwd.SourceManual},
		{Name: "manual-rule", Direction: portfwd.DirectionDirect, Port: 23003, Remark: "手动", Source: portfwd.SourceManual},
		{Name: "local-stun", Direction: portfwd.DirectionLocal, Port: 23004, Remark: "[STUN] x", Source: portfwd.SourceManual},
	}
	for i := range rows {
		if err := db.Create(&rows[i]).Error; err != nil {
			t.Fatal(err)
		}
	}

	adoptLegacyStunRules()

	if got, _ := findForwardByName("old-stun"); got.Source != portfwd.SourceStun {
		t.Fatalf("按备注前缀应回填 source: %+v", got)
	}
	if got, _ := findForwardByName("stun.by-name"); got.Source != portfwd.SourceStun {
		t.Fatalf("按 name 前缀应回填 source: %+v", got)
	}
	if got, _ := findForwardByName("manual-rule"); got.Source != portfwd.SourceManual {
		t.Fatalf("手动规则不应被回填: %+v", got)
	}
	if got, _ := findForwardByName("local-stun"); got.Source != portfwd.SourceManual {
		t.Fatalf("非 direct 规则不应被回填: %+v", got)
	}
}
