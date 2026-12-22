package shareddata

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"chaos-go/internal/framework/config"
	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
)

func TestCryptoOpenEdgeCases(t *testing.T) {
	key := bytes.Repeat([]byte{1}, 32)

	// enc 不匹配按明文原样返回
	wrapped := []byte(`{"v":1,"enc":"other","data":"AAA"}`)
	if got, err := Open(key, wrapped); err != nil || !bytes.Equal(got, wrapped) {
		t.Fatalf("enc 不匹配应原样返回: %q %v", got, err)
	}
	// envelope 但 key 未初始化
	if _, err := Open(nil, []byte(`{"v":1,"enc":"aes-256-gcm","data":"AAA"}`)); err == nil {
		t.Fatalf("无 key 解封应报错")
	}
	// data 不是合法 base64
	if _, err := Open(key, []byte(`{"v":1,"enc":"aes-256-gcm","data":"!!!"}`)); err == nil {
		t.Fatalf("非法 base64 应报错")
	}
	// 密文短于 nonce
	short := []byte(`{"v":1,"enc":"aes-256-gcm","data":"QUFBQQ=="}`)
	if _, err := Open(key, short); err == nil {
		t.Fatalf("过短密文应报错")
	}
}

func TestRepositoryWrapperAndErrors(t *testing.T) {
	g := testutil.NewTestDB(t, &SharedMessage{})
	repo := NewRepository()
	if _, _, err := repo.SaveOrUpsert("n", "t", "p", "m", "mqtt"); err != nil {
		t.Fatalf("SaveOrUpsert 失败: %v", err)
	}
	latest, err := repo.ListLatestPerChannel()
	if err != nil || len(latest) != 1 || latest[0].Topic != "t" {
		t.Fatalf("ListLatestPerChannel 不正确: %+v %v", latest, err)
	}

	sqlDB, err := g.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := sqlDB.Close(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.SaveOrUpsert("n2", "t2", "p2", "m2", "mqtt"); err == nil {
		t.Fatalf("DB 关闭后 SaveOrUpsert 应报错")
	}
	if err := repo.MarkProvider("m", "mqtt"); err == nil {
		t.Fatalf("DB 关闭后 MarkProvider 应报错")
	}
	if _, err := repo.ListLatestPerChannelLike(""); err == nil {
		t.Fatalf("DB 关闭后 ListLatestPerChannelLike 应报错")
	}
	if _, err := repo.ListByTopic("t"); err == nil {
		t.Fatalf("DB 关闭后 ListByTopic 应报错")
	}
	if _, err := repo.SoftDeleteTopic("t"); err == nil {
		t.Fatalf("DB 关闭后 SoftDeleteTopic 应报错")
	}
}

type failingStartStopProvider struct {
	*fakeProvider
	startErr error
	stopErr  error
}

func (f *failingStartStopProvider) Start(context.Context) error { return f.startErr }
func (f *failingStartStopProvider) Stop() error {
	f.mu.Lock()
	f.stopped = true
	f.mu.Unlock()
	return f.stopErr
}

func TestServiceNodeIDStatusAndDuplicateRegister(t *testing.T) {
	setShareddataCfg(t, func(s *config.ShareddataConfig) {
		s.NodeID = "cfg-node"
	})
	oldDefault := defaultSvc
	defaultSvc = nil
	t.Cleanup(func() { defaultSvc = oldDefault })

	if got := ServiceNodeID(); got != "cfg-node" {
		t.Fatalf("无 defaultSvc 应回退 config node_id: %q", got)
	}

	svc := NewService(NewRepository())
	disabled := newFakeProvider("dup", "node-disabled")
	disabled.enabled = false
	svc.Register(disabled)
	svc.Register(disabled) // 同名覆盖
	if len(svc.Providers()) != 1 {
		t.Fatalf("同名 provider 应覆盖而非新增: len=%d", len(svc.Providers()))
	}
	if got := svc.NodeID(); got != "" {
		t.Fatalf("仅 disabled provider 时 NodeID 应为空: %q", got)
	}
	if st := svc.StatusMap(); len(st) != 1 || st["dup"].Enabled {
		t.Fatalf("StatusMap 不正确: %+v", st)
	}

	enabled := newFakeProvider("dup", "node-enabled")
	svc.Register(enabled)
	if got := svc.NodeID(); got != "node-enabled" {
		t.Fatalf("应返回 enabled provider 的 NodeID: %q", got)
	}
	if len(svc.Providers()) != 1 || len(svc.StatusMap()) != 1 {
		t.Fatalf("同名覆盖后应仍只有 1 个 provider")
	}

	defaultSvc = svc
	if got := ServiceNodeID(); got != "node-enabled" {
		t.Fatalf("有 defaultSvc 时应使用其 NodeID: %q", got)
	}

	// defaultSvc 存在但其节点全部 disabled 时返回空，不回退 config
	svc2 := NewService(NewRepository())
	svc2.Register(disabled)
	defaultSvc = svc2
	if got := ServiceNodeID(); got != "" {
		t.Fatalf("defaultSvc 无 enabled 时应返回空: %q", got)
	}
}

func TestServiceStartStopProviderErrors(t *testing.T) {
	svc := NewService(NewRepository())
	fp := &failingStartStopProvider{
		fakeProvider: newFakeProvider("bad", "node-x"),
		startErr:     errors.New("start failed"),
		stopErr:      errors.New("stop failed"),
	}
	svc.Register(fp)
	svc.Start()
	svc.Stop()
	_, stopped, _ := fp.snapshot()
	if !stopped {
		t.Fatalf("Stop 应调用 provider.Stop")
	}
}

func TestServiceThrottleAndDBErrors(t *testing.T) {
	t.Run("throttle skips second broadcast", func(t *testing.T) {
		setShareddataCfg(t, func(s *config.ShareddataConfig) {
			s.Providers = map[string]config.ProviderThrottle{
				"fake": {MinIntervalSec: 60},
			}
		})
		testutil.NewTestDB(t, &SharedMessage{})
		svc := NewService(NewRepository())
		fake := newFakeProvider("fake", "node-th")
		svc.Register(fake)
		if _, err := svc.Broadcast(context.Background(), "t/1", "p1"); err != nil {
			t.Fatalf("第一次 Broadcast 失败: %v", err)
		}
		if _, err := svc.Broadcast(context.Background(), "t/2", "p2"); err != nil {
			t.Fatalf("第二次 Broadcast 失败: %v", err)
		}
		_, _, sent := fake.snapshot()
		if len(sent) != 1 {
			t.Fatalf("节流期间第二次广播应被跳过，sent=%d", len(sent))
		}
	})

	t.Run("db failures propagate", func(t *testing.T) {
		g := testutil.NewTestDB(t, &SharedMessage{})
		if err := g.Exec("DROP TABLE shared_messages").Error; err != nil {
			t.Fatal(err)
		}
		svc := NewService(NewRepository())
		fake := newFakeProvider("fake", "node-db")
		svc.Register(fake)

		if err := fake.Dispatch(context.Background(), &SharedMessage{
			MsgID: "m1", NodeID: "remote", Topic: "t", Payload: "p", Provider: "fake",
		}); err == nil {
			t.Fatalf("handleInbound 落库失败应返回错误")
		}
		if _, err := svc.Broadcast(context.Background(), "t", "p"); err == nil {
			t.Fatalf("Broadcast 落库失败应返回错误")
		}
		if _, err := svc.Ingest(context.Background(), "t", "p", "", ""); err == nil {
			t.Fatalf("Ingest 落库失败应返回错误")
		}
	})
}

func TestPluginDefaultStartAllStopAll(t *testing.T) {
	app := config.GetConfig()
	oldShared := app.Shareddata
	oldMqtt := app.Mqtt
	t.Cleanup(func() {
		app.Shareddata = oldShared
		app.Mqtt = oldMqtt
	})

	oldDefault := defaultSvc
	t.Cleanup(func() {
		defaultSvc = oldDefault
		svcOnce = sync.Once{}
	})

	// node_id 为空：StartAll 直接跳过
	svcOnce = sync.Once{}
	defaultSvc = nil
	app.Shareddata.NodeID = ""
	app.Mqtt.Enabled = false
	if err := StartAll(); err != nil {
		t.Fatalf("StartAll 失败: %v", err)
	}
	if defaultSvc != nil || Default() != nil {
		t.Fatalf("node_id 为空时不应创建 Service")
	}
	StopAll()

	// node_id 非空、MQTT 关闭：创建空 registry 的 Service 并启动
	svcOnce = sync.Once{}
	app.Shareddata.NodeID = "node-all"
	if err := StartAll(); err != nil {
		t.Fatalf("StartAll 失败: %v", err)
	}
	if defaultSvc == nil || Default() != defaultSvc {
		t.Fatalf("StartAll 应初始化全局 Service")
	}
	if len(defaultSvc.Providers()) != 0 {
		t.Fatalf("未配置 MQTT/Supabase 时不应注册 provider")
	}
	StopAll()
}

func setupShareddataRouter(t *testing.T, svc *Service) *web.Router {
	t.Helper()
	old := defaultSvc
	defaultSvc = svc
	t.Cleanup(func() { defaultSvc = old })
	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)
	return r
}

func TestHandlerErrorBranches(t *testing.T) {
	t.Run("service nil validation and unavailable", func(t *testing.T) {
		old := defaultSvc
		defaultSvc = nil
		t.Cleanup(func() { defaultSvc = old })
		r := web.NewRouter()
		g := r.Group("/api/v1")
		g.Use(envelope.Middleware())
		RegisterV1(g)

		for _, tc := range []struct {
			path string
			data map[string]any
			msg  string
		}{
			{"/api/v1/shareddata/broadcast", map[string]any{"Topic": "t"}, "Payload 不能为空"},
			{"/api/v1/shareddata/webhook", map[string]any{"Topic": ""}, "Topic 不能为空"},
			{"/api/v1/shareddata/webhook", map[string]any{"Topic": "t"}, "Payload 不能为空"},
			{"/api/v1/shareddata/deleteTopic", map[string]any{"Topic": ""}, "Topic 不能为空"},
		} {
			out := sdCall(t, r, tc.path, tc.data)
			if out.Code != 40001 || out.Message != tc.msg {
				t.Fatalf("%s 校验不正确: %+v", tc.path, out)
			}
		}
		for _, tc := range []struct {
			path string
			data map[string]any
		}{
			{"/api/v1/shareddata/webhook", map[string]any{"Topic": "t", "Payload": "p"}},
			{"/api/v1/shareddata/listLatest", map[string]any{}},
			{"/api/v1/shareddata/deleteTopic", map[string]any{"Topic": "t"}},
		} {
			out := sdCall(t, r, tc.path, tc.data)
			if out.Code != 50000 || out.Message != "shareddata service 尚未启动" {
				t.Fatalf("%s 无 service 响应不正确: %+v", tc.path, out)
			}
		}
	})

	t.Run("db errors become internal errors", func(t *testing.T) {
		g := testutil.NewTestDB(t, &SharedMessage{})
		if err := g.Exec("DROP TABLE shared_messages").Error; err != nil {
			t.Fatal(err)
		}
		svc := NewService(NewRepository())
		r := setupShareddataRouter(t, svc)
		for _, tc := range []struct {
			path string
			data map[string]any
		}{
			{"/api/v1/shareddata/broadcast", map[string]any{"Topic": "t", "Payload": "p"}},
			{"/api/v1/shareddata/webhook", map[string]any{"Topic": "t", "Payload": "p"}},
			{"/api/v1/shareddata/listLatest", map[string]any{}},
			{"/api/v1/shareddata/deleteTopic", map[string]any{"Topic": "t"}},
		} {
			out := sdCall(t, r, tc.path, tc.data)
			if out.Code != 50000 {
				t.Fatalf("%s DB 错误应返回 50000: %+v", tc.path, out)
			}
		}
	})

	t.Run("webhook fallback node and msg id", func(t *testing.T) {
		testutil.NewTestDB(t, &SharedMessage{})
		svc := NewService(NewRepository())
		r := setupShareddataRouter(t, svc)
		out := sdCall(t, r, "/api/v1/shareddata/webhook", map[string]any{"Topic": "t", "Payload": "p"})
		if out.Code != 0 {
			t.Fatalf("webhook 失败: %+v", out)
		}
		var dto SharedMessageDTO
		if err := json.Unmarshal(out.Data, &dto); err != nil {
			t.Fatalf("解析 webhook 响应失败: %v", err)
		}
		if dto.NodeID != "webhook" || dto.MsgID == "" || dto.IsSelf {
			t.Fatalf("webhook 兜底字段不正确: %+v", dto)
		}
	})
}
