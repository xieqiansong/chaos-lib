package shareddata

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"chaos-go/internal/framework/config"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

// MqttProvider 用 eclipse/paho.mqtt.golang 连接 MQTT broker，
// 独立实现 SyncProvider 接口。允许未来替换 / 共存 / 同时跑多个实例。
type MqttProvider struct {
	*BaseProvider

	name string
	cfg  config.MqttConfig

	nodeIDMu sync.RWMutex
	nodeID   string

	// 加密
	encryptMu        sync.RWMutex
	encryptKey       []byte
	effectiveEncrypt bool

	// 连接管理
	connMu     sync.Mutex
	client     mqtt.Client
	generation uint64

	tokenMu      sync.Mutex
	connectToken mqtt.Token
	connectAt    time.Time

	subMu       sync.Mutex
	subscribed  bool
	subscribing bool

	offlineMu    sync.Mutex
	offlineSince time.Time

	// watchdog 生命周期
	runOnce sync.Once
	done    chan struct{}

	// 最后错误（供 Status 查询）
	statusMu  sync.RWMutex
	lastError string
}

// NewMqttProvider 从配置构造主 broker provider（Name 固定为 "mqtt"），不启动连接。
// Enable=false 时 Start() 会立即返回 ErrDisabled。
// NodeID / Encrypt / EncryptKey 统一从 config.shareddata 读（mqtt 旧配置兜底）。
func NewMqttProvider(cfg config.MqttConfig) *MqttProvider {
	return NewNamedMqttProvider("mqtt", cfg)
}

// NewNamedMqttProvider 构造指定 provider 名称的实例，供 mqtt.additional 多 broker 并行使用。
func NewNamedMqttProvider(name string, cfg config.MqttConfig) *MqttProvider {
	p := &MqttProvider{
		BaseProvider: &BaseProvider{},
		name:         name,
		cfg:          cfg,
		done:         make(chan struct{}),
	}
	// NodeID：shareddata.node_id（迁移后的唯一入口）
	nodeID := config.GetConfig().Shareddata.NodeID
	if nodeID != "" {
		p.nodeID = nodeID
	} else {
		slog.Error("MQTT provider: shareddata.node_id 未配置，Start 时将返回 ErrNodeIDEmpty")
	}
	p.initCrypto()
	return p
}

// Name 实现 SyncProvider。
func (p *MqttProvider) Name() string { return p.name }

func (p *MqttProvider) getNodeID() string {
	p.nodeIDMu.RLock()
	defer p.nodeIDMu.RUnlock()
	return p.nodeID
}

func (p *MqttProvider) initCrypto() {
	p.encryptMu.Lock()
	defer p.encryptMu.Unlock()

	// 从 shareddata 模块级配置读（迁移后的唯一入口）
	scfg := config.GetConfig().Shareddata
	encryptOn := scfg.Encrypt
	encryptKeyStr := scfg.EncryptKey

	if !encryptOn || encryptKeyStr == "" {
		p.effectiveEncrypt = false
		p.encryptKey = nil
		return
	}
	key := ParseKey(encryptKeyStr)
	if len(key) != 32 {
		slog.Error("shareddata: encrypt=true 但 encrypt_key 无效（需 32 字节 hex/base64），本会话按明文运行", "keyLen", len(key))
		p.effectiveEncrypt = false
		p.encryptKey = nil
		return
	}
	p.effectiveEncrypt = true
	p.encryptKey = key
}

func (p *MqttProvider) effectiveEncryptOn() bool {
	p.encryptMu.RLock()
	defer p.encryptMu.RUnlock()
	return p.effectiveEncrypt
}

func (p *MqttProvider) encryptKeySnapshot() []byte {
	p.encryptMu.RLock()
	defer p.encryptMu.RUnlock()
	return p.encryptKey
}

// wireMessage 是 MQTT 传输层的内部报文格式（Envelope），
type wireMessage struct {
	ID      string `json:"id"`
	NodeID  string `json:"node_id"`
	Channel string `json:"channel"`
	Payload string `json:"payload"`
	Ts      string `json:"ts"`
}

func normalizePrefix(p string) string {
	if !strings.HasSuffix(p, "/") {
		return p + "/"
	}
	return p
}

// ---------- SyncProvider 生命周期 ----------

// Start 实现 SyncProvider。阻塞到 ctx 取消或 provider 禁用。
// 实际连接建立由后台 watchdog goroutine 异步完成。
func (p *MqttProvider) Start(ctx context.Context) error {
	if !p.cfg.Enabled {
		return ErrDisabled
	}
	if p.nodeID == "" {
		slog.Error("MQTT provider: 无法启动，shareddata.node_id 未配置", "broker", p.cfg.Broker)
		return ErrNodeIDEmpty
	}
	slog.Info("MQTT provider 正在连接 broker（失败会在后台重试）", "provider", p.name, "broker", p.cfg.Broker)

	p.runOnce.Do(func() {
		go p.watchdog(ctx)
	})
	return nil
}

// Stop 实现 SyncProvider。可重复调用。
func (p *MqttProvider) Stop() error {
	select {
	case <-p.done:
		// 已关闭
	default:
		close(p.done)
	}
	p.connMu.Lock()
	c := p.client
	p.connMu.Unlock()
	if c != nil {
		c.Disconnect(0)
	}
	return nil
}

// Status 实现 SyncProvider。
func (p *MqttProvider) Status() ProviderStatus {
	p.statusMu.RLock()
	errMsg := p.lastError
	p.statusMu.RUnlock()
	return ProviderStatus{
		Enabled:   p.cfg.Enabled,
		Connected: p.isConnected(),
		Encrypt:   p.effectiveEncryptOn(),
		LastError: errMsg,
		NodeID:    p.getNodeID(),
		Detail:    p.cfg.Broker + " prefix=" + normalizePrefix(p.cfg.Prefix),
	}
}

func (p *MqttProvider) isConnected() bool {
	p.connMu.Lock()
	c := p.client
	p.connMu.Unlock()
	return c != nil && c.IsConnectionOpen()
}

// ---------- 出站 Send ----------

// Send 实现 SyncProvider。将 SharedMessage 通过 MQTT 发出。
// Provider 内部不负责去重，调用者保证同一条消息只发一次。
func (p *MqttProvider) Send(ctx context.Context, msg *SharedMessage) error {
	if !p.cfg.Enabled {
		return ErrDisabled
	}
	c := p.currentClient()
	if c == nil || !c.IsConnectionOpen() {
		return ErrNotReady
	}

	wm := wireMessage{
		ID:      msg.MsgID,
		NodeID:  msg.NodeID,
		Channel: msg.Topic,
		Payload: msg.Payload,
		Ts:      time.Now().UTC().Format(time.RFC3339),
	}
	payload, err := json.Marshal(wm)
	if err != nil {
		return err
	}
	if p.effectiveEncryptOn() {
		payload, err = Seal(p.encryptKeySnapshot(), payload)
		if err != nil {
			return err
		}
	}
	topic := normalizePrefix(p.cfg.Prefix) + msg.Topic
	token := c.Publish(topic, 1, false, payload)
	if !token.WaitTimeout(10 * time.Second) {
		return errors.New("mqttprovider: publish timeout")
	}
	return token.Error()
}
