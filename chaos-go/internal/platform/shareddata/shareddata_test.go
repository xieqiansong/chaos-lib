package shareddata

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"chaos-go/internal/framework/envelope"
	"chaos-go/internal/framework/testutil"
	"chaos-go/internal/framework/web"
)

func TestCryptoKeyAndEnvelope(t *testing.T) {
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	if got := ParseKey(hex.EncodeToString(key)); !bytes.Equal(got, key) {
		t.Fatalf("ParseKey(hex) 不一致")
	}
	if got := ParseKey(base64.StdEncoding.EncodeToString(key)); !bytes.Equal(got, key) {
		t.Fatalf("ParseKey(base64) 不一致")
	}
	if ParseKey("not-a-key") != nil || ParseKey("") != nil {
		t.Fatalf("非法 key 应返回 nil")
	}

	plain := []byte(`{"hello":"世界"}`)
	wrapped, err := Seal(key, plain)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	if !bytes.Contains(wrapped, []byte("aes-256-gcm")) {
		t.Fatalf("封装应包含加密算法标识: %s", wrapped)
	}
	got, err := Open(key, wrapped)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("Open 还原失败: %s", got)
	}

	// 明文原样返回
	got, err = Open(key, []byte("plain-text"))
	if err != nil || string(got) != "plain-text" {
		t.Fatalf("明文应原样返回: %q, %v", got, err)
	}

	// 错误 key / 短 key
	if _, err := Seal(make([]byte, 16), plain); err == nil {
		t.Fatalf("短 key Seal 应报错")
	}
	otherKey := make([]byte, 32)
	if _, err := rand.Read(otherKey); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(otherKey, wrapped); err == nil {
		t.Fatalf("错误 key Open 应报错")
	}
}

func TestRepositoryDedupeAndQueries(t *testing.T) {
	testutil.NewTestDB(t, &SharedMessage{})
	repo := NewRepository()

	rec, created, err := repo.SaveOrUpsert("nodeA", "topic/a", "payload1", "msg1", "mqtt")
	if err != nil || !created || rec.Count != 1 {
		t.Fatalf("首次保存不正确: rec=%+v created=%v err=%v", rec, created, err)
	}
	dup, created, err := repo.SaveOrUpsert("nodeA", "topic/a", "payload1", "msg2", "webhook")
	if err != nil || created || dup.Count != 2 || dup.MsgID != "msg2" || dup.ID != rec.ID {
		t.Fatalf("重复消息应累加计数: %+v created=%v err=%v", dup, created, err)
	}

	if _, _, err := repo.SaveOrUpsert("nodeB", "topic/b", "payload2", "msg3", "webhook"); err != nil {
		t.Fatalf("保存 topic/b: %v", err)
	}

	all, err := repo.ListLatestPerChannelLike("")
	if err != nil || len(all) != 2 {
		t.Fatalf("ListLatestPerChannelLike 应返回 2 条: len=%d err=%v", len(all), err)
	}
	filtered, err := repo.ListLatestPerChannelLike("topic/a")
	if err != nil || len(filtered) != 1 || filtered[0].Topic != "topic/a" {
		t.Fatalf("前缀过滤不正确: %+v err=%v", filtered, err)
	}

	byTopic, err := repo.ListByTopic("topic/a")
	if err != nil || len(byTopic) != 1 || byTopic[0].Count != 2 {
		t.Fatalf("ListByTopic 不正确: %+v err=%v", byTopic, err)
	}

	// MarkProvider 只在 provider 为空时生效
	if _, _, err := repo.SaveOrUpsert("nodeC", "topic/c", "payload3", "msg4", ""); err != nil {
		t.Fatalf("保存 topic/c: %v", err)
	}
	if err := repo.MarkProvider("msg4", "mqtt"); err != nil {
		t.Fatalf("MarkProvider: %v", err)
	}
	if err := repo.MarkProvider("msg4", "other"); err != nil {
		t.Fatalf("MarkProvider 第二次: %v", err)
	}
	rows, _ := repo.ListByTopic("topic/c")
	if len(rows) != 1 || rows[0].Provider != "mqtt" {
		t.Fatalf("MarkProvider 不应覆盖已有渠道: %+v", rows)
	}

	deleted, err := repo.SoftDeleteTopic("topic/b")
	if err != nil || deleted != 1 {
		t.Fatalf("SoftDeleteTopic deleted=%d err=%v", deleted, err)
	}
	all, err = repo.ListLatestPerChannelLike("")
	if err != nil || len(all) != 2 {
		t.Fatalf("软删后应剩 2 条: %+v err=%v", all, err)
	}
}

type fakeProvider struct {
	*BaseProvider
	name    string
	nodeID  string
	enabled bool

	mu      sync.Mutex
	started bool
	stopped bool
	sent    []SharedMessage
}

func newFakeProvider(name, nodeID string) *fakeProvider {
	return &fakeProvider{BaseProvider: &BaseProvider{}, name: name, nodeID: nodeID, enabled: true}
}

func (f *fakeProvider) Name() string { return f.name }
func (f *fakeProvider) Start(ctx context.Context) error {
	f.mu.Lock()
	f.started = true
	f.mu.Unlock()
	return nil
}
func (f *fakeProvider) Stop() error {
	f.mu.Lock()
	f.stopped = true
	f.mu.Unlock()
	return nil
}
func (f *fakeProvider) Send(ctx context.Context, msg *SharedMessage) error {
	f.mu.Lock()
	f.sent = append(f.sent, *msg)
	f.mu.Unlock()
	return nil
}
func (f *fakeProvider) Status() ProviderStatus {
	return ProviderStatus{Enabled: f.enabled, Connected: true, NodeID: f.nodeID}
}
func (f *fakeProvider) snapshot() (started, stopped bool, sent []SharedMessage) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.started, f.stopped, append([]SharedMessage(nil), f.sent...)
}

func TestServiceBroadcastIngestAndStop(t *testing.T) {
	testutil.NewTestDB(t, &SharedMessage{})
	svc := NewService(NewRepository())
	fake := newFakeProvider("fake", "node-test")
	svc.Register(fake)
	svc.Start()

	ctx := context.Background()
	rec, err := svc.Broadcast(ctx, "topic/x", "hello")
	if err != nil {
		t.Fatalf("Broadcast: %v", err)
	}
	if rec.Topic != "topic/x" || rec.NodeID != "node-test" || rec.Payload != "hello" {
		t.Fatalf("广播消息字段不正确: %+v", rec)
	}

	in, err := svc.Ingest(ctx, "topic/y", "payload2", "", "")
	if err != nil {
		t.Fatalf("Ingest: %v", err)
	}
	if in.NodeID != "node-test" || in.Provider != "webhook" {
		t.Fatalf("入站消息字段不正确: %+v", in)
	}

	// Provider.OnReceive 回调：经 Dispatch 进入 handleInbound 落库
	if err := fake.Dispatch(ctx, &SharedMessage{
		MsgID: "remote-msg-1", NodeID: "remote-node", Topic: "topic/z", Payload: "p3", Provider: "fake",
	}); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}

	_, _, sent := fake.snapshot()
	if len(sent) != 2 {
		t.Fatalf("fake provider 应收到 2 次 Send（Broadcast + Ingest），实际 %d", len(sent))
	}

	latest, err := svc.ListLatestPerChannel("")
	if err != nil || len(latest) != 3 {
		t.Fatalf("ListLatestPerChannel 应有 3 个 topic: len=%d err=%v", len(latest), err)
	}
	if _, err := svc.SoftDeleteTopic("topic/y"); err != nil {
		t.Fatalf("SoftDeleteTopic: %v", err)
	}
	latest, _ = svc.ListLatestPerChannel("")
	if len(latest) != 2 {
		t.Fatalf("软删后应剩 2 个 topic，实际 %d", len(latest))
	}

	// 节流判定
	if !svc.shouldSend("p", 0) || !svc.shouldSend("p", 60) {
		t.Fatalf("首次/无限流应允许发送")
	}
	svc.markSent("p")
	if svc.shouldSend("p", 60) {
		t.Fatalf("刚发送后 60s 内应被节流")
	}
	if !svc.shouldSend("p", 0) {
		t.Fatalf("interval=0 不应节流")
	}

	// Stop 取消并调用 provider.Stop
	svc.Stop()
	_, stopped, _ := fake.snapshot()
	if !stopped {
		t.Fatalf("Stop 应调用 provider.Stop")
	}

	// 未 Start 的 Service 调用 Stop 不应 panic
	NewService(NewRepository()).Stop()
}

type sdEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func sdCall(t *testing.T, h http.Handler, path string, data any) sdEnvelope {
	t.Helper()
	if data == nil {
		data = map[string]any{}
	}
	body, _ := json.Marshal(map[string]any{"action": "call", "data": data})
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out sdEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	return out
}

func TestShareddataHTTPContract(t *testing.T) {
	testutil.NewTestDB(t, &SharedMessage{})
	svc := NewService(NewRepository())
	fake := newFakeProvider("fake", "node-test")
	svc.Register(fake)
	svc.Start()
	defer svc.Stop()

	old := defaultSvc
	defaultSvc = svc
	defer func() { defaultSvc = old }()

	r := web.NewRouter()
	g := r.Group("/api/v1")
	g.Use(envelope.Middleware())
	RegisterV1(g)

	// broadcast
	out := sdCall(t, r, "/api/v1/shareddata/broadcast", map[string]any{"Topic": "t1", "Payload": "p1"})
	if out.Code != 0 {
		t.Fatalf("broadcast 失败: %+v", out)
	}
	var dto SharedMessageDTO
	if err := json.Unmarshal(out.Data, &dto); err != nil {
		t.Fatalf("解析 broadcast data: %v", err)
	}
	if dto.Topic != "t1" || dto.Payload != "p1" || !dto.IsSelf {
		t.Fatalf("broadcast DTO 不正确: %+v", dto)
	}

	// 缺少必填字段
	bad := sdCall(t, r, "/api/v1/shareddata/broadcast", map[string]any{"Topic": ""})
	if bad.Code != 40001 || bad.Message != "Topic 不能为空" {
		t.Fatalf("缺少 Topic 应报 40001: %+v", bad)
	}

	// webhook 入站（外部节点 → IsSelf=false）
	out = sdCall(t, r, "/api/v1/shareddata/webhook", map[string]any{
		"Topic": "t2", "Payload": "p2", "NodeID": "remote-node", "MsgID": "m-web-1",
	})
	if out.Code != 0 {
		t.Fatalf("webhook 失败: %+v", out)
	}
	if err := json.Unmarshal(out.Data, &dto); err != nil {
		t.Fatalf("解析 webhook data: %v", err)
	}
	if dto.NodeID != "remote-node" || dto.IsSelf || dto.Provider != "webhook" {
		t.Fatalf("webhook DTO 不正确: %+v", dto)
	}

	// listLatest
	out = sdCall(t, r, "/api/v1/shareddata/listLatest", map[string]any{"Prefix": "t"})
	if out.Code != 0 {
		t.Fatalf("listLatest 失败: %+v", out)
	}
	var list []SharedMessageDTO
	if err := json.Unmarshal(out.Data, &list); err != nil {
		t.Fatalf("解析 listLatest: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("listLatest 应返回 2 条，得到 %+v", list)
	}

	// status
	out = sdCall(t, r, "/api/v1/shareddata/status", map[string]any{})
	if out.Code != 0 {
		t.Fatalf("status 失败: %+v", out)
	}
	var st struct {
		Enabled   bool                      `json:"enabled"`
		NodeID    string                    `json:"node_id"`
		Providers map[string]ProviderStatus `json:"providers"`
	}
	if err := json.Unmarshal(out.Data, &st); err != nil {
		t.Fatalf("解析 status: %v", err)
	}
	if !st.Enabled || st.NodeID != "node-test" || !st.Providers["fake"].Enabled {
		t.Fatalf("status 不正确: %+v", st)
	}

	// deleteTopic
	out = sdCall(t, r, "/api/v1/shareddata/deleteTopic", map[string]any{"Topic": "t2"})
	if out.Code != 0 {
		t.Fatalf("deleteTopic 失败: %+v", out)
	}
	var del struct {
		Topic   string `json:"Topic"`
		Deleted int64  `json:"Deleted"`
	}
	if err := json.Unmarshal(out.Data, &del); err != nil || del.Deleted != 1 {
		t.Fatalf("deleteTopic 结果不正确: %+v err=%v", del, err)
	}

	// Service 未启动时 status 返回 enabled=false
	defaultSvc = nil
	out = sdCall(t, r, "/api/v1/shareddata/status", map[string]any{})
	if out.Code != 0 || !strings.Contains(string(out.Data), `"enabled":false`) {
		t.Fatalf("无 service 时 status 应 enabled=false: %+v", out)
	}
	unavailable := sdCall(t, r, "/api/v1/shareddata/broadcast", map[string]any{"Topic": "x", "Payload": "y"})
	if unavailable.Code != 50000 || unavailable.Message != "shareddata service 尚未启动" {
		t.Fatalf("无 service 时 broadcast 应返回 503 envelope: %+v", unavailable)
	}
}

// 确认 fakeProvider 满足 SyncProvider 接口。
var _ SyncProvider = (*fakeProvider)(nil)
