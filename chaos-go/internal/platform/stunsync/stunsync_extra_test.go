package stunsync

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"chaos-go/internal/framework/config"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/platform/shareddata"
)

type syncProvider struct {
	*shareddata.BaseProvider
	name   string
	nodeID string

	mu   sync.Mutex
	sent []*shareddata.SharedMessage
}

func newSyncProvider(nodeID string) *syncProvider {
	return &syncProvider{BaseProvider: &shareddata.BaseProvider{}, name: "fake", nodeID: nodeID}
}

func (p *syncProvider) Name() string                { return p.name }
func (p *syncProvider) Start(context.Context) error { return nil }
func (p *syncProvider) Stop() error                 { return nil }
func (p *syncProvider) Send(_ context.Context, msg *shareddata.SharedMessage) error {
	p.mu.Lock()
	p.sent = append(p.sent, msg)
	p.mu.Unlock()
	return nil
}
func (p *syncProvider) Status() shareddata.ProviderStatus {
	return shareddata.ProviderStatus{Enabled: true, Connected: true, NodeID: p.nodeID}
}
func (p *syncProvider) messages() []*shareddata.SharedMessage {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]*shareddata.SharedMessage(nil), p.sent...)
}

type httpDoFunc func(method, url string, body []byte, headers map[string]string) (int, []byte, error)

func withHTTPDo(t *testing.T, fn httpDoFunc) {
	t.Helper()
	old := httpDo
	httpDo = fn
	t.Cleanup(func() { httpDo = old })
}

func setSyncConfig(t *testing.T, nodeID, token string) {
	t.Helper()
	app := config.GetConfig()
	oldShared := app.Shareddata
	oldLucky := app.Lucky
	shared := oldShared
	shared.NodeID = nodeID
	lucky := oldLucky
	lucky.OpenToken = token
	app.Shareddata = shared
	app.Lucky = lucky
	t.Cleanup(func() {
		app.Shareddata = oldShared
		app.Lucky = oldLucky
	})
}

func TestEnabledAndRunSyncDefaults(t *testing.T) {
	t.Run("no token", func(t *testing.T) {
		setSyncConfig(t, "node-stun", "")
		if enabled() {
			t.Fatalf("无 token 时 enabled 应为 false")
		}
		RunSync()
	})
	t.Run("token set but no shareddata service", func(t *testing.T) {
		setSyncConfig(t, "node-stun", "tok")
		if enabled() {
			t.Fatalf("shareddata Service 未启动时 enabled 应为 false")
		}
		RunSync()
		run() // 同样因 Service 未启动直接返回
	})
}

func TestRunWithSuccess(t *testing.T) {
	setSyncConfig(t, "node-stun", "tok")
	testutil.NewTestDB(t, &shareddata.SharedMessage{})

	var gotMethod, gotURL string
	withHTTPDo(t, func(method, url string, _ []byte, _ map[string]string) (int, []byte, error) {
		gotMethod, gotURL = method, url
		body := `{"ModuleEnable":true,"list":[` +
			`{"Enable":true,"Name":"r1","TargetAddrList":["10.0.0.1:8080","10.0.0.2:80"],"PublicAddr":"1.2.3.4:9000"},` +
			`{"Enable":false,"Name":"disabled","TargetAddrList":["10.0.0.1:8080"],"PublicAddr":"1.2.3.4:9000"}` +
			`]}`
		return 200, []byte(body), nil
	})

	fake := newSyncProvider("node-stun")
	svc := shareddata.NewService(shareddata.NewRepository())
	svc.Register(fake)

	before := time.Now().Unix()
	runWith(svc)
	after := time.Now().Unix()

	if gotMethod != "GET" {
		t.Fatalf("HTTP 方法应为 GET: %q", gotMethod)
	}
	wantURL := "http://localhost:16601/api/stunrulelist?openToken=tok"
	if gotURL != wantURL {
		t.Fatalf("请求 URL 不正确: got=%q want=%q", gotURL, wantURL)
	}

	msgs := fake.messages()
	if len(msgs) != 1 {
		t.Fatalf("应广播 1 条 bundle，实际 %d", len(msgs))
	}
	sent := msgs[0]
	if sent.Topic != "stun/node-stun" || sent.NodeID != "node-stun" || sent.Provider != "fake" {
		t.Fatalf("广播元数据不正确: %+v", sent)
	}
	var b stunBundle
	if err := json.Unmarshal([]byte(sent.Payload), &b); err != nil {
		t.Fatalf("解析 bundle 失败: %v", err)
	}
	if b.NodeID != "node-stun" || b.TTLSeconds != 3600 {
		t.Fatalf("bundle 头部不正确: %+v", b)
	}
	if b.GeneratedAt < before || b.GeneratedAt > after {
		t.Fatalf("GeneratedAt 不在预期区间: %d [%d,%d]", b.GeneratedAt, before, after)
	}
	if len(b.Rules) != 1 {
		t.Fatalf("应只推送 1 条启用规则，实际 %d: %+v", len(b.Rules), b.Rules)
	}
	want := stunEntry{Name: "r1", TargetHost: "10.0.0.1", TargetPort: "8080", PublicHost: "1.2.3.4", PublicPort: "9000"}
	if b.Rules[0] != want {
		t.Fatalf("规则映射不正确: got=%+v want=%+v", b.Rules[0], want)
	}
}

func TestRunWithFailureBranches(t *testing.T) {
	validBody := `{"ModuleEnable":true,"list":[{"Enable":true,"Name":"r1","PublicAddr":"1.2.3.4:9000"}]}`

	t.Run("http error", func(t *testing.T) {
		setSyncConfig(t, "node-stun", "tok")
		testutil.NewTestDB(t, &shareddata.SharedMessage{})
		withHTTPDo(t, func(string, string, []byte, map[string]string) (int, []byte, error) {
			return 0, nil, errors.New("network down")
		})
		fake := newSyncProvider("node-stun")
		svc := shareddata.NewService(shareddata.NewRepository())
		svc.Register(fake)
		runWith(svc)
		if len(fake.messages()) != 0 {
			t.Fatalf("HTTP 错误不应广播")
		}
	})

	t.Run("non 200", func(t *testing.T) {
		setSyncConfig(t, "node-stun", "tok")
		testutil.NewTestDB(t, &shareddata.SharedMessage{})
		withHTTPDo(t, func(string, string, []byte, map[string]string) (int, []byte, error) {
			return 500, []byte(validBody), nil
		})
		fake := newSyncProvider("node-stun")
		svc := shareddata.NewService(shareddata.NewRepository())
		svc.Register(fake)
		runWith(svc)
		if len(fake.messages()) != 0 {
			t.Fatalf("非 200 不应广播")
		}
	})

	t.Run("invalid json", func(t *testing.T) {
		setSyncConfig(t, "node-stun", "tok")
		testutil.NewTestDB(t, &shareddata.SharedMessage{})
		withHTTPDo(t, func(string, string, []byte, map[string]string) (int, []byte, error) {
			return 200, []byte("not-json"), nil
		})
		fake := newSyncProvider("node-stun")
		svc := shareddata.NewService(shareddata.NewRepository())
		svc.Register(fake)
		runWith(svc)
		if len(fake.messages()) != 0 {
			t.Fatalf("非法 JSON 不应广播")
		}
	})

	t.Run("broadcast error", func(t *testing.T) {
		setSyncConfig(t, "node-stun", "tok")
		db := testutil.NewTestDB(t, &shareddata.SharedMessage{})
		if err := db.Exec("DROP TABLE shared_messages").Error; err != nil {
			t.Fatal(err)
		}
		withHTTPDo(t, func(string, string, []byte, map[string]string) (int, []byte, error) {
			return 200, []byte(validBody), nil
		})
		fake := newSyncProvider("node-stun")
		svc := shareddata.NewService(shareddata.NewRepository())
		svc.Register(fake)
		runWith(svc)
		if len(fake.messages()) != 0 {
			t.Fatalf("广播失败不应产生发送记录")
		}
	})
}
