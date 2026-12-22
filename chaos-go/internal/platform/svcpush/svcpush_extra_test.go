package svcpush

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"chaos-go/internal/domain/svcregistry"
	"chaos-go/internal/framework/config"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/platform/shareddata"
)

type pushProvider struct {
	*shareddata.BaseProvider
	name   string
	nodeID string

	mu   sync.Mutex
	sent []*shareddata.SharedMessage
}

func newPushProvider(nodeID string) *pushProvider {
	return &pushProvider{BaseProvider: &shareddata.BaseProvider{}, name: "fake", nodeID: nodeID}
}

func (p *pushProvider) Name() string                { return p.name }
func (p *pushProvider) Start(context.Context) error { return nil }
func (p *pushProvider) Stop() error                 { return nil }
func (p *pushProvider) Send(_ context.Context, msg *shareddata.SharedMessage) error {
	p.mu.Lock()
	p.sent = append(p.sent, msg)
	p.mu.Unlock()
	return nil
}
func (p *pushProvider) Status() shareddata.ProviderStatus {
	return shareddata.ProviderStatus{Enabled: true, Connected: true, NodeID: p.nodeID}
}
func (p *pushProvider) messages() []*shareddata.SharedMessage {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]*shareddata.SharedMessage(nil), p.sent...)
}

func setLocalNodeID(t *testing.T, nodeID string) {
	t.Helper()
	app := config.GetConfig()
	old := app.Shareddata
	cp := old
	cp.NodeID = nodeID
	app.Shareddata = cp
	t.Cleanup(func() { app.Shareddata = old })
}

func TestPushBundleSuccess(t *testing.T) {
	setLocalNodeID(t, "local-node")
	db := testutil.NewTestDB(t, &shareddata.SharedMessage{}, &svcregistry.ServiceRegistry{})

	rows := []svcregistry.ServiceRegistry{
		{
			ServiceKey: "svc-a", ServiceName: "服务A", UnifiedPort: 18001, ProviderNode: "node-b",
			InternalPort: 8080, ExposeMode: "local", ExposureNode: "exp-a", ForwardHost: "fh-a",
			GatewayHint: "gw-a", Status: 1,
		},
		{
			ServiceKey: "svc-b", ServiceName: "服务B", UnifiedPort: 18002, ProviderNode: "node-a",
			InternalPort: 9090, ExposeMode: "remote", ExposureNode: "exp-b", ForwardHost: "fh-b",
			GatewayHint: "gw-b", Status: 1,
		},
		{ServiceKey: "svc-off", ServiceName: "停用", UnifiedPort: 18003, ProviderNode: "node-c", InternalPort: 7070, Status: 0},
	}
	for i := range rows {
		status := rows[i].Status
		if err := db.Create(&rows[i]).Error; err != nil {
			t.Fatalf("seed registry: %v", err)
		}
		// GORM 会把 default:1 的零值改写成 1，这里显式落回 0 以覆盖停用条目
		if status == 0 {
			if err := db.Model(&rows[i]).Update("status", 0).Error; err != nil {
				t.Fatalf("seed status=0: %v", err)
			}
		}
	}

	fake := newPushProvider("local-node")
	svc := shareddata.NewService(shareddata.NewRepository())
	svc.Register(fake)

	before := time.Now().Unix()
	if err := pushBundle(svc); err != nil {
		t.Fatalf("pushBundle 失败: %v", err)
	}
	after := time.Now().Unix()

	msgs := fake.messages()
	if len(msgs) != 1 {
		t.Fatalf("应广播 1 条 bundle，实际 %d", len(msgs))
	}
	sent := msgs[0]
	if sent.Topic != "svcreg/local-node" || sent.Provider != "fake" || sent.NodeID != "local-node" {
		t.Fatalf("广播消息元数据不正确: %+v", sent)
	}
	var b bundlePayload
	if err := json.Unmarshal([]byte(sent.Payload), &b); err != nil {
		t.Fatalf("解析 bundle 失败: %v", err)
	}
	if b.NodeID != "local-node" || b.TTLSeconds != defaultTTL {
		t.Fatalf("bundle 头部不正确: %+v", b)
	}
	if b.GeneratedAt < before || b.GeneratedAt > after {
		t.Fatalf("GeneratedAt 不在预期区间: got=%d before=%d after=%d", b.GeneratedAt, before, after)
	}
	if len(b.Services) != 2 {
		t.Fatalf("应只包含 2 条活跃服务，实际 %d: %+v", len(b.Services), b.Services)
	}
	wantB := entryPayload{
		ServiceKey: "svc-b", ServiceName: "服务B", UnifiedPort: 18002, ProviderNode: "node-a",
		InternalPort: 9090, ExposeMode: "remote", ExposureNode: "exp-b", ForwardHost: "fh-b",
		GatewayHint: "gw-b", Status: 1,
	}
	if b.Services[0] != wantB {
		t.Fatalf("排序/字段映射不正确: got=%+v want=%+v", b.Services[0], wantB)
	}
	if b.Services[1].ServiceKey != "svc-a" || b.Services[1].ExposureNode != "exp-a" || b.Services[1].ForwardHost != "fh-a" {
		t.Fatalf("第二条服务映射不正确: %+v", b.Services[1])
	}
}

func TestPushBundleEmptyServices(t *testing.T) {
	setLocalNodeID(t, "empty-node")
	testutil.NewTestDB(t, &shareddata.SharedMessage{}, &svcregistry.ServiceRegistry{})

	fake := newPushProvider("empty-node")
	svc := shareddata.NewService(shareddata.NewRepository())
	svc.Register(fake)
	if err := pushBundle(svc); err != nil {
		t.Fatalf("pushBundle 失败: %v", err)
	}
	msgs := fake.messages()
	if len(msgs) != 1 || msgs[0].Topic != "svcreg/empty-node" {
		t.Fatalf("应广播空服务 bundle: %+v", msgs)
	}
	var b bundlePayload
	if err := json.Unmarshal([]byte(msgs[0].Payload), &b); err != nil {
		t.Fatalf("解析 bundle 失败: %v", err)
	}
	if b.Services == nil || len(b.Services) != 0 {
		t.Fatalf("空服务列表应为非 nil 空切片: %#v", b.Services)
	}
}

func TestPushBundleErrors(t *testing.T) {
	t.Run("find active error", func(t *testing.T) {
		setLocalNodeID(t, "local-node")
		db := testutil.NewTestDB(t, &shareddata.SharedMessage{}, &svcregistry.ServiceRegistry{})
		if err := db.Exec("DROP TABLE service_registry").Error; err != nil {
			t.Fatal(err)
		}
		fake := newPushProvider("local-node")
		svc := shareddata.NewService(shareddata.NewRepository())
		svc.Register(fake)
		err := pushBundle(svc)
		if err == nil || !strings.Contains(err.Error(), "查询活跃服务失败") {
			t.Fatalf("查询失败应包装错误: %v", err)
		}
		if len(fake.messages()) != 0 {
			t.Fatalf("查询失败不应广播")
		}
	})

	t.Run("broadcast error", func(t *testing.T) {
		setLocalNodeID(t, "local-node")
		db := testutil.NewTestDB(t, &shareddata.SharedMessage{}, &svcregistry.ServiceRegistry{})
		if err := db.Exec("DROP TABLE shared_messages").Error; err != nil {
			t.Fatal(err)
		}
		fake := newPushProvider("local-node")
		svc := shareddata.NewService(shareddata.NewRepository())
		svc.Register(fake)
		err := pushBundle(svc)
		if err == nil || !strings.Contains(err.Error(), "广播失败") {
			t.Fatalf("广播失败应包装错误: %v", err)
		}
	})
}

func TestNowUnixAndRegistryChange(t *testing.T) {
	now := time.Now().Unix()
	if got := nowUnix(); got < now || got > time.Now().Unix() {
		t.Fatalf("nowUnix 返回值异常: %d", got)
	}
	OnRegistryChange(&svcregistry.ServiceRegistry{ServiceKey: "svc-a"}, "update")
	OnRegistryChange(&svcregistry.ServiceRegistry{ServiceKey: "svc-a"}, "delete")
}
