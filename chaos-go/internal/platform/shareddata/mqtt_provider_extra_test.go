package shareddata

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"chaos-go/internal/framework/config"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

// ---------- 测试替身 ----------

type fakeToken struct {
	waitResult  bool
	err         error
	done        <-chan struct{}
	waitStarted chan struct{}
	waitBlock   <-chan struct{}
	startOnce   sync.Once
}

var closedTokenDone = func() <-chan struct{} {
	ch := make(chan struct{})
	close(ch)
	return ch
}()

func (t *fakeToken) Wait() bool { return t.WaitTimeout(0) }

func (t *fakeToken) WaitTimeout(time.Duration) bool {
	if t.waitStarted != nil {
		t.startOnce.Do(func() { close(t.waitStarted) })
	}
	if t.waitBlock != nil {
		<-t.waitBlock
	}
	return t.waitResult
}

func (t *fakeToken) Done() <-chan struct{} {
	if t.done != nil {
		return t.done
	}
	return closedTokenDone
}

func (t *fakeToken) Error() error { return t.err }

type fakeMqttClient struct {
	mu              sync.Mutex
	connected       bool
	open            bool
	connectCalls    int
	disconnectCall  int
	subscribeCalls  int
	publishCalls    int
	lastTopic       string
	lastSubTopic    string
	lastPayload     []byte
	connectToken    *fakeToken
	subscribeToken  *fakeToken
	publishToken    *fakeToken
	subscribeSignal chan struct{}
	signalOnce      sync.Once
}

func newFakeMqttClient() *fakeMqttClient { return &fakeMqttClient{} }

func (c *fakeMqttClient) IsConnected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.connected
}

func (c *fakeMqttClient) IsConnectionOpen() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.open
}

func (c *fakeMqttClient) Connect() mqtt.Token {
	c.mu.Lock()
	c.connectCalls++
	tok := c.connectToken
	c.mu.Unlock()
	if tok == nil {
		return &fakeToken{waitResult: true}
	}
	return tok
}

func (c *fakeMqttClient) Disconnect(uint) {
	c.mu.Lock()
	c.disconnectCall++
	c.mu.Unlock()
}

func (c *fakeMqttClient) Publish(topic string, _ byte, _ bool, payload interface{}) mqtt.Token {
	c.mu.Lock()
	c.publishCalls++
	c.lastTopic = topic
	if b, ok := payload.([]byte); ok {
		c.lastPayload = append([]byte(nil), b...)
	}
	tok := c.publishToken
	c.mu.Unlock()
	if tok == nil {
		return &fakeToken{waitResult: true}
	}
	return tok
}

func (c *fakeMqttClient) Subscribe(topic string, _ byte, _ mqtt.MessageHandler) mqtt.Token {
	c.mu.Lock()
	c.subscribeCalls++
	c.lastSubTopic = topic
	tok := c.subscribeToken
	sig := c.subscribeSignal
	c.mu.Unlock()
	if sig != nil {
		c.signalOnce.Do(func() { close(sig) })
	}
	if tok == nil {
		return &fakeToken{waitResult: true}
	}
	return tok
}

func (c *fakeMqttClient) SubscribeMultiple(map[string]byte, mqtt.MessageHandler) mqtt.Token {
	return &fakeToken{waitResult: true}
}
func (c *fakeMqttClient) Unsubscribe(...string) mqtt.Token     { return &fakeToken{waitResult: true} }
func (c *fakeMqttClient) AddRoute(string, mqtt.MessageHandler) {}
func (c *fakeMqttClient) OptionsReader() mqtt.ClientOptionsReader {
	return mqtt.ClientOptionsReader{}
}

func (c *fakeMqttClient) stats() (connect, disconnect, subscribe, publish int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.connectCalls, c.disconnectCall, c.subscribeCalls, c.publishCalls
}

func (c *fakeMqttClient) published() (string, []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lastTopic, append([]byte(nil), c.lastPayload...)
}

type fakeMqttMessage struct {
	topic   string
	payload []byte
}

func (m *fakeMqttMessage) Duplicate() bool   { return false }
func (m *fakeMqttMessage) Qos() byte         { return 0 }
func (m *fakeMqttMessage) Retained() bool    { return false }
func (m *fakeMqttMessage) Topic() string     { return m.topic }
func (m *fakeMqttMessage) MessageID() uint16 { return 0 }
func (m *fakeMqttMessage) Payload() []byte   { return m.payload }
func (m *fakeMqttMessage) Ack()              {}

func setShareddataCfg(t *testing.T, mutate func(*config.ShareddataConfig)) {
	t.Helper()
	app := config.GetConfig()
	old := app.Shareddata
	cp := old
	if old.Providers != nil {
		cp.Providers = make(map[string]config.ProviderThrottle, len(old.Providers))
		for k, v := range old.Providers {
			cp.Providers[k] = v
		}
	}
	mutate(&cp)
	app.Shareddata = cp
	t.Cleanup(func() { app.Shareddata = old })
}

func waitFor(t *testing.T, timeout time.Duration, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待超时: %s", desc)
		}
		time.Sleep(time.Millisecond)
	}
}

func mqttSubState(p *MqttProvider) (subscribed, subscribing bool) {
	p.subMu.Lock()
	defer p.subMu.Unlock()
	return p.subscribed, p.subscribing
}

// ---------- 测试 ----------

func TestNormalizePrefix(t *testing.T) {
	cases := map[string]string{
		"":     "/",
		"a":    "a/",
		"a/":   "a/",
		"a/b":  "a/b/",
		"a/b/": "a/b/",
		"/":    "/",
	}
	for in, want := range cases {
		if got := normalizePrefix(in); got != want {
			t.Fatalf("normalizePrefix(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestMqttProviderConstructorsAndCrypto(t *testing.T) {
	t.Run("plain", func(t *testing.T) {
		setShareddataCfg(t, func(s *config.ShareddataConfig) {
			s.NodeID = "node-1"
			s.Encrypt = false
			s.EncryptKey = ""
		})
		p := NewMqttProvider(config.MqttConfig{Broker: "tcp://b:1883", Prefix: "pre"})
		if p.Name() != "mqtt" {
			t.Fatalf("Name 应为 mqtt: %q", p.Name())
		}
		if p.getNodeID() != "node-1" {
			t.Fatalf("nodeID 不正确: %q", p.getNodeID())
		}
		if p.effectiveEncryptOn() || p.encryptKeySnapshot() != nil {
			t.Fatalf("未开启加密时不应有密钥")
		}
		if got := p.clientID(); got != "chaos-share-node-1" {
			t.Fatalf("主 provider clientID 不正确: %q", got)
		}
		p2 := NewNamedMqttProvider("mqtt-2", config.MqttConfig{})
		if p2.Name() != "mqtt-2" {
			t.Fatalf("Name 不正确: %q", p2.Name())
		}
		if got := p2.clientID(); got != "chaos-share-node-1-mqtt-2" {
			t.Fatalf("附加 provider clientID 不正确: %q", got)
		}
		p3 := NewMqttProvider(config.MqttConfig{ClientID: "custom-client"})
		if got := p3.clientID(); got != "custom-client" {
			t.Fatalf("显式 clientID 不应被覆盖: %q", got)
		}
	})

	t.Run("valid hex key", func(t *testing.T) {
		keyHex := strings.Repeat("01", 32)
		setShareddataCfg(t, func(s *config.ShareddataConfig) {
			s.NodeID = "node-1"
			s.Encrypt = true
			s.EncryptKey = keyHex
		})
		p := NewMqttProvider(config.MqttConfig{})
		if !p.effectiveEncryptOn() {
			t.Fatalf("有效 key 应开启加密")
		}
		key := p.encryptKeySnapshot()
		if len(key) != 32 || !bytes.Equal(key, ParseKey(keyHex)) {
			t.Fatalf("加密 key 快照不正确: len=%d", len(key))
		}
	})

	t.Run("invalid key falls back plaintext", func(t *testing.T) {
		setShareddataCfg(t, func(s *config.ShareddataConfig) {
			s.NodeID = "node-1"
			s.Encrypt = true
			s.EncryptKey = "not-a-valid-key"
		})
		p := NewMqttProvider(config.MqttConfig{})
		if p.effectiveEncryptOn() || p.encryptKeySnapshot() != nil {
			t.Fatalf("无效 key 应降级明文")
		}
	})
}

func TestMqttProviderStartBoundaries(t *testing.T) {
	setShareddataCfg(t, func(s *config.ShareddataConfig) {
		s.NodeID = ""
		s.Encrypt = false
	})
	disabled := NewMqttProvider(config.MqttConfig{Enabled: false})
	if err := disabled.Start(context.Background()); !errors.Is(err, ErrDisabled) {
		t.Fatalf("禁用时 Start 应返回 ErrDisabled: %v", err)
	}
	noNode := NewMqttProvider(config.MqttConfig{Enabled: true})
	if err := noNode.Start(context.Background()); !errors.Is(err, ErrNodeIDEmpty) {
		t.Fatalf("缺 node_id 时 Start 应返回 ErrNodeIDEmpty: %v", err)
	}
}

func TestMqttProviderStartStopStatus(t *testing.T) {
	setShareddataCfg(t, func(s *config.ShareddataConfig) {
		s.NodeID = "node-start"
		s.Encrypt = false
	})
	p := NewMqttProvider(config.MqttConfig{
		Enabled: true,
		Broker:  "tcp://unused:1883",
		Prefix:  "pp",
	})
	fc := newFakeMqttClient()
	fc.open = true
	fc.connected = true
	p.client = fc
	p.recordError("boom")

	ctx, cancel := context.WithCancel(context.Background())
	if err := p.Start(ctx); err != nil {
		t.Fatalf("Start 失败: %v", err)
	}
	waitFor(t, 2*time.Second, "watchdog 触发订阅", func() bool {
		_, _, sub, _ := fc.stats()
		return sub > 0
	})
	waitFor(t, 2*time.Second, "订阅完成", func() bool {
		subscribed, _ := mqttSubState(p)
		return subscribed
	})
	cancel()

	st := p.Status()
	if !st.Enabled || !st.Connected || st.Encrypt {
		t.Fatalf("Status 基本字段不正确: %+v", st)
	}
	if st.NodeID != "node-start" || st.LastError != "boom" || st.Detail != "tcp://unused:1883 prefix=pp/" {
		t.Fatalf("Status 详情不正确: %+v", st)
	}

	if err := p.Stop(); err != nil {
		t.Fatalf("Stop 失败: %v", err)
	}
	if err := p.Stop(); err != nil {
		t.Fatalf("重复 Stop 应成功: %v", err)
	}
	_, disconnects, _, _ := fc.stats()
	if disconnects != 2 {
		t.Fatalf("每次 Stop 应断开客户端，实际 %d", disconnects)
	}

	// 没有 client 时 Stop 也不应 panic，Status.Connected=false
	pNil := NewNamedMqttProvider("mqtt-nil", config.MqttConfig{Enabled: true, Broker: "b"})
	if err := pNil.Stop(); err != nil {
		t.Fatalf("无 client Stop 失败: %v", err)
	}
	if pNil.Status().Connected {
		t.Fatalf("无 client 时 Connected 应为 false")
	}
}

func TestMqttProviderSend(t *testing.T) {
	setShareddataCfg(t, func(s *config.ShareddataConfig) {
		s.NodeID = "node-send"
		s.Encrypt = false
	})
	p := NewMqttProvider(config.MqttConfig{Enabled: false})
	msg := &SharedMessage{MsgID: "m1", NodeID: "node-send", Topic: "chan/a", Payload: "hello"}
	if err := p.Send(context.Background(), msg); !errors.Is(err, ErrDisabled) {
		t.Fatalf("禁用时 Send 应返回 ErrDisabled: %v", err)
	}

	p.cfg.Enabled = true
	p.cfg.Prefix = "pre"
	if err := p.Send(context.Background(), msg); !errors.Is(err, ErrNotReady) {
		t.Fatalf("无连接时 Send 应返回 ErrNotReady: %v", err)
	}

	fc := newFakeMqttClient()
	fc.open = true
	p.client = fc
	if err := p.Send(context.Background(), msg); err != nil {
		t.Fatalf("Send 失败: %v", err)
	}
	topic, payload := fc.published()
	if topic != "pre/chan/a" {
		t.Fatalf("发布 topic 不正确: %q", topic)
	}
	var wm wireMessage
	if err := json.Unmarshal(payload, &wm); err != nil {
		t.Fatalf("解析发布报文失败: %v", err)
	}
	if wm.ID != "m1" || wm.NodeID != "node-send" || wm.Channel != "chan/a" || wm.Payload != "hello" || wm.Ts == "" {
		t.Fatalf("wireMessage 字段不正确: %+v", wm)
	}
	if _, err := time.Parse(time.RFC3339, wm.Ts); err != nil {
		t.Fatalf("Ts 应为 RFC3339: %q %v", wm.Ts, err)
	}

	// token 返回错误
	fc.publishToken = &fakeToken{waitResult: true, err: errors.New("publish failed")}
	if err := p.Send(context.Background(), msg); err == nil || err.Error() != "publish failed" {
		t.Fatalf("Publish 错误应透传: %v", err)
	}

	// token 超时
	fc.publishToken = &fakeToken{waitResult: false}
	if err := p.Send(context.Background(), msg); err == nil || !strings.Contains(err.Error(), "publish timeout") {
		t.Fatalf("Publish 超时应报错: %v", err)
	}

	// 加密发送
	key := bytes.Repeat([]byte{3}, 32)
	p.effectiveEncrypt = true
	p.encryptKey = key
	fc.publishToken = nil
	if err := p.Send(context.Background(), msg); err != nil {
		t.Fatalf("加密 Send 失败: %v", err)
	}
	_, sealed := fc.published()
	plain, err := Open(key, sealed)
	if err != nil {
		t.Fatalf("加密报文应能用同一 key 解开: %v", err)
	}
	var wm2 wireMessage
	if err := json.Unmarshal(plain, &wm2); err != nil || wm2.ID != "m1" {
		t.Fatalf("解密后报文不正确: %s %v", plain, err)
	}

	// 加密开启但 key 非法 -> Seal 报错
	p.encryptKey = []byte{1}
	if err := p.Send(context.Background(), msg); err == nil || !strings.Contains(err.Error(), "32 bytes") {
		t.Fatalf("非法 key 加密应报错: %v", err)
	}
}

func TestMqttProviderHandleMessage(t *testing.T) {
	setShareddataCfg(t, func(s *config.ShareddataConfig) {
		s.NodeID = "node-self"
		s.Encrypt = false
	})
	p := NewMqttProvider(config.MqttConfig{Prefix: "pre/"})
	fc := newFakeMqttClient()

	var got []*SharedMessage
	handlerErr := error(nil)
	p.OnReceive(func(ctx context.Context, msg *SharedMessage) error {
		got = append(got, msg)
		return handlerErr
	})
	mkMsg := func(wm wireMessage, topic string) *fakeMqttMessage {
		b, err := json.Marshal(wm)
		if err != nil {
			t.Fatal(err)
		}
		return &fakeMqttMessage{topic: topic, payload: b}
	}

	// 明文正常消息，topic 去掉 prefix
	p.handleMessage(fc, mkMsg(wireMessage{ID: "m1", NodeID: "remote", Payload: "p1"}, "pre/chan/a"))
	if len(got) != 1 {
		t.Fatalf("应分发 1 条消息，实际 %d", len(got))
	}
	m := got[0]
	if m.MsgID != "m1" || m.NodeID != "remote" || m.Topic != "chan/a" || m.Payload != "p1" || m.Provider != "mqtt" {
		t.Fatalf("入站消息映射不正确: %+v", m)
	}

	// 加密消息正常解密
	key := bytes.Repeat([]byte{7}, 32)
	p.effectiveEncrypt = true
	p.encryptKey = key
	inner, _ := json.Marshal(wireMessage{ID: "m2", NodeID: "remote", Payload: "p2"})
	sealed, err := Seal(key, inner)
	if err != nil {
		t.Fatal(err)
	}
	p.handleMessage(fc, &fakeMqttMessage{topic: "pre/chan/b", payload: sealed})
	if len(got) != 2 || got[1].MsgID != "m2" || got[1].Payload != "p2" {
		t.Fatalf("加密消息解密分发失败: %+v", got)
	}

	// 加密密文过短 -> 丢弃
	p.handleMessage(fc, &fakeMqttMessage{topic: "pre/x", payload: []byte(`{"v":1,"enc":"aes-256-gcm","data":"AAAA"}`)})
	if len(got) != 2 {
		t.Fatalf("解密失败消息应丢弃")
	}

	// key 未初始化但报文是 envelope -> 丢弃
	p.effectiveEncrypt = false
	p.encryptKey = nil
	p.handleMessage(fc, &fakeMqttMessage{topic: "pre/x", payload: []byte(`{"v":1,"enc":"aes-256-gcm","data":"AAAA"}`)})
	if len(got) != 2 {
		t.Fatalf("无 key 的加密报文应丢弃")
	}

	// 非法 JSON
	p.handleMessage(fc, &fakeMqttMessage{topic: "pre/x", payload: []byte("not-json")})
	if len(got) != 2 {
		t.Fatalf("非法 JSON 应丢弃")
	}

	// 缺 id
	p.handleMessage(fc, mkMsg(wireMessage{NodeID: "remote", Payload: "p"}, "pre/x"))
	if len(got) != 2 {
		t.Fatalf("缺 id 应丢弃")
	}

	// 自己发的
	p.handleMessage(fc, mkMsg(wireMessage{ID: "self", NodeID: "node-self", Payload: "p"}, "pre/x"))
	if len(got) != 2 {
		t.Fatalf("自己发的消息应跳过")
	}

	// NodeID 为空不视为自己
	p.handleMessage(fc, mkMsg(wireMessage{ID: "empty-node", NodeID: "", Payload: "p"}, "pre/x"))
	if len(got) != 3 || got[2].MsgID != "empty-node" {
		t.Fatalf("空 NodeID 消息应分发")
	}

	// handler 返回错误不 panic，且已调用
	handlerErr = errors.New("dispatch failed")
	p.handleMessage(fc, mkMsg(wireMessage{ID: "err", NodeID: "remote", Payload: "p"}, "pre/x"))
	if len(got) != 4 {
		t.Fatalf("handler 报错仍应调用一次，len=%d", len(got))
	}
}

func TestMqttProviderConnHelpers(t *testing.T) {
	setShareddataCfg(t, func(s *config.ShareddataConfig) {
		s.NodeID = "node-conn"
		s.Encrypt = false
	})
	p := NewMqttProvider(config.MqttConfig{Enabled: true, Broker: "b", Prefix: "pre"})
	fc := newFakeMqttClient()
	p.client = fc

	// currentClient / clientIsCurrent
	if p.currentClient() != fc {
		t.Fatalf("currentClient 应返回已安装 client")
	}
	p.generation = 4
	if !p.clientIsCurrent(4) || p.clientIsCurrent(3) {
		t.Fatalf("clientIsCurrent 判定不正确")
	}

	// resetSubscription
	p.subscribed = true
	p.resetSubscription()
	if subscribed, _ := mqttSubState(p); subscribed {
		t.Fatalf("resetSubscription 应清除 subscribed")
	}

	// ensureSubscribed 已订阅 / 正在订阅时直接返回
	p.subscribed = true
	p.ensureSubscribed(fc)
	if _, _, sub, _ := fc.stats(); sub != 0 {
		t.Fatalf("已订阅时不应重复 Subscribe")
	}
	p.subscribed = false
	p.subscribing = true
	p.ensureSubscribed(fc)
	if _, _, sub, _ := fc.stats(); sub != 0 {
		t.Fatalf("正在订阅时不应重复 Subscribe")
	}
	p.subscribing = false

	// ensureSubscribed 成功路径
	fc.subscribeSignal = make(chan struct{})
	fc.subscribeToken = &fakeToken{waitResult: true}
	p.ensureSubscribed(fc)
	select {
	case <-fc.subscribeSignal:
	case <-time.After(2 * time.Second):
		t.Fatalf("未触发 Subscribe")
	}
	waitFor(t, 2*time.Second, "订阅成功", func() bool {
		subscribed, subscribing := mqttSubState(p)
		return subscribed && !subscribing
	})
	if fc.lastSubTopic != "pre/#" {
		t.Fatalf("订阅 topic 不正确: %q", fc.lastSubTopic)
	}

	// ensureSubscribed 错误 token
	_, _, subBefore, _ := fc.stats()
	fc.subscribeToken = &fakeToken{waitResult: true, err: errors.New("sub err")}
	p.resetSubscription()
	p.ensureSubscribed(fc)
	waitFor(t, 2*time.Second, "订阅失败处理", func() bool {
		subscribed, subscribing := mqttSubState(p)
		_, _, subNow, _ := fc.stats()
		return subNow > subBefore && !subscribing && !subscribed
	})

	// ensureSubscribed 超时 token
	fc.subscribeToken = &fakeToken{waitResult: false}
	p.resetSubscription()
	p.ensureSubscribed(fc)
	waitFor(t, 2*time.Second, "订阅超时处理", func() bool {
		subscribed, subscribing := mqttSubState(p)
		return !subscribing && !subscribed
	})

	// ensureSubscribed 期间 client 被替换 -> 不应置为已订阅
	p.resetSubscription()
	block := make(chan struct{})
	started := make(chan struct{})
	fc2 := newFakeMqttClient()
	fc2.subscribeToken = &fakeToken{waitResult: true, waitStarted: started, waitBlock: block}
	p.client = fc2
	p.ensureSubscribed(fc2)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatalf("订阅 goroutine 未开始")
	}
	p.client = fc
	close(block)
	waitFor(t, 2*time.Second, "旧 client 订阅丢弃", func() bool {
		subscribed, subscribing := mqttSubState(p)
		return !subscribing && !subscribed
	})

	// tryConnect 幂等：未完成的 connectToken 不重复 Connect
	connectTokenDone := make(chan struct{})
	fc.connectToken = &fakeToken{waitResult: true, done: connectTokenDone}
	p.tryConnect(fc)
	if p.connectToken == nil || p.connectAt.IsZero() {
		t.Fatalf("tryConnect 应记录 token 与时间")
	}
	connectsBefore, _, _, _ := fc.stats()
	p.tryConnect(fc)
	connectsAfter, _, _, _ := fc.stats()
	if connectsAfter != connectsBefore {
		t.Fatalf("未完成连接不应重复 Connect: before=%d after=%d", connectsBefore, connectsAfter)
	}
	p.clearConnectToken()
	if p.connectToken != nil {
		t.Fatalf("clearConnectToken 应清空 token")
	}
}

func TestMqttProviderTickBranches(t *testing.T) {
	setShareddataCfg(t, func(s *config.ShareddataConfig) {
		s.NodeID = "node-tick"
		s.Encrypt = false
	})

	// 已连接且 open 分支：清离线时间与 connectToken，触发订阅
	p := NewMqttProvider(config.MqttConfig{Enabled: true, Broker: "b", Prefix: "pre"})
	fc := newFakeMqttClient()
	fc.open = true
	fc.connected = true
	p.client = fc
	p.offlineSince = time.Now().Add(-5 * time.Second)
	p.connectToken = &fakeToken{waitResult: true}
	p.tick()
	p.offlineMu.Lock()
	offline := p.offlineSince
	p.offlineMu.Unlock()
	if !offline.IsZero() {
		t.Fatalf("连接恢复后 offlineSince 应清零: %v", offline)
	}
	if p.connectToken != nil {
		t.Fatalf("连接恢复后 connectToken 应清空")
	}
	waitFor(t, 2*time.Second, "tick 触发订阅", func() bool {
		subscribed, subscribing := mqttSubState(p)
		return subscribed && !subscribing
	})

	// 未 open 且未 connected：尝试连接；随后 tick 在连接未完成时直接返回
	p2 := NewMqttProvider(config.MqttConfig{Enabled: true, Broker: "b"})
	fc2 := newFakeMqttClient()
	pendingDone := make(chan struct{})
	fc2.connectToken = &fakeToken{waitResult: false, done: pendingDone}
	p2.client = fc2
	p2.tick()
	p2.offlineMu.Lock()
	p2Offline := p2.offlineSince
	p2.offlineMu.Unlock()
	if p2Offline.IsZero() {
		t.Fatalf("未连接时 tick 应记录 offlineSince")
	}
	connects1, _, _, _ := fc2.stats()
	if connects1 != 1 || p2.connectToken == nil {
		t.Fatalf("tick 应尝试连接一次: connects=%d", connects1)
	}
	p2.tick()
	connects2, _, _, _ := fc2.stats()
	if connects2 != 1 {
		t.Fatalf("连接尝试未超时时不应重复连接: connects=%d", connects2)
	}

	// connectToken 完成且带错误：清理后重新连接
	closed := make(chan struct{})
	close(closed)
	p2.connectToken = &fakeToken{waitResult: true, err: errors.New("connect failed"), done: closed}
	fc2.connectToken = &fakeToken{waitResult: false, done: make(chan struct{})}
	p2.tick()
	connects3, _, _, _ := fc2.stats()
	if connects3 != 2 || p2.connectToken == nil {
		t.Fatalf("失败后应清理并重新连接: connects=%d", connects3)
	}

	// connected=true 但尚未 open（自动重连中）且离线时间未超 TTL：不重建
	fc2.mu.Lock()
	fc2.connected = true
	fc2.open = false
	fc2.mu.Unlock()
	p2.clearConnectToken()
	p2.offlineSince = time.Now()
	p2.tick()
	p2.offlineMu.Lock()
	stillOffline := p2.offlineSince
	p2.offlineMu.Unlock()
	if stillOffline.IsZero() {
		t.Fatalf("自动重连中 offlineSince 不应清零")
	}
}

func TestMqttWatchdogAndBuildOptions(t *testing.T) {
	setShareddataCfg(t, func(s *config.ShareddataConfig) {
		s.NodeID = "node-wd"
		s.Encrypt = false
	})
	p := NewMqttProvider(config.MqttConfig{
		Enabled:  true,
		Broker:   "tcp://b:1883",
		Prefix:   "pre",
		Username: "user",
		Password: "pass",
		ClientID: "cid",
	})
	fc := newFakeMqttClient()
	fc.open = true
	fc.connected = true
	p.client = fc

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p.watchdog(ctx)
	waitFor(t, 2*time.Second, "watchdog tick 触发订阅", func() bool {
		subscribed, subscribing := mqttSubState(p)
		return subscribed && !subscribing
	})

	opts := p.buildClientOptions(9)
	if opts == nil {
		t.Fatalf("buildClientOptions 不应返回 nil")
	}
}
