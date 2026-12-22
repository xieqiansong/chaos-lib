package shareddata

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"github.com/eclipse/paho.mqtt.golang"
)

// ---------- watchdog & 连接管理 ----------

const (
	watchdogInterval = 10 * time.Second
	maxReconnectWait = 30 * time.Second
	opWaitTimeout    = 10 * time.Second
	connectStuckTTL  = 60 * time.Second
	stuckOfflineTTL  = 2 * time.Minute
)

func (p *MqttProvider) currentClient() mqtt.Client {
	p.connMu.Lock()
	defer p.connMu.Unlock()
	return p.client
}

func (p *MqttProvider) clientIsCurrent(gen uint64) bool {
	p.connMu.Lock()
	defer p.connMu.Unlock()
	return p.generation == gen
}

func (p *MqttProvider) installClient() (mqtt.Client, mqtt.Client, uint64) {
	p.connMu.Lock()
	defer p.connMu.Unlock()
	p.generation++
	gen := p.generation
	old := p.client
	c := mqtt.NewClient(p.buildClientOptions(gen))
	p.client = c
	return old, c, gen
}

func (p *MqttProvider) tryConnect(c mqtt.Client) {
	p.tokenMu.Lock()
	defer p.tokenMu.Unlock()
	if p.connectToken != nil {
		select {
		case <-p.connectToken.Done():
		default:
			return
		}
	}
	p.connectToken = c.Connect()
	p.connectAt = time.Now()
}

func (p *MqttProvider) clearConnectToken() {
	p.tokenMu.Lock()
	defer p.tokenMu.Unlock()
	p.connectToken = nil
}

func (p *MqttProvider) resetSubscription() {
	p.subMu.Lock()
	p.subscribed = false
	p.subMu.Unlock()
}

func (p *MqttProvider) ensureSubscribed(c mqtt.Client) {
	p.subMu.Lock()
	if p.subscribed || p.subscribing {
		p.subMu.Unlock()
		return
	}
	p.subscribing = true
	p.subMu.Unlock()

	go func() {
		token := c.Subscribe(normalizePrefix(p.cfg.Prefix)+"#", 1, nil)
		ok := token.WaitTimeout(opWaitTimeout)
		err := token.Error()

		p.connMu.Lock()
		current := p.client
		p.connMu.Unlock()
		if current != c {
			p.subMu.Lock()
			p.subscribing = false
			p.subMu.Unlock()
			return
		}

		p.subMu.Lock()
		p.subscribing = false
		if ok && err == nil {
			p.subscribed = true
		}
		p.subMu.Unlock()

		switch {
		case !ok:
			slog.Warn("MQTT provider: 订阅超时，稍后重试")
		case err != nil:
			slog.Warn("MQTT provider: 订阅失败，稍后重试", "err", err)
		default:
			slog.Info("MQTT provider: 已订阅", "provider", p.name)
		}
	}()
}

func (p *MqttProvider) rebuild(reason string) {
	old, c, gen := p.installClient()
	p.resetSubscription()
	p.clearConnectToken()
	p.offlineMu.Lock()
	p.offlineSince = time.Now()
	p.offlineMu.Unlock()

	if old == nil {
		slog.Info("MQTT provider: 客户端已初始化", "generation", gen)
	} else {
		go old.Disconnect(0)
		slog.Warn("MQTT provider: 客户端已重建", "reason", reason, "generation", gen)
	}
	p.tryConnect(c)
}

func (p *MqttProvider) buildClientOptions(gen uint64) *mqtt.ClientOptions {
	opts := mqtt.NewClientOptions()
	opts.AddBroker(p.cfg.Broker)
	opts.SetClientID(p.clientID())
	opts.SetAutoReconnect(true)
	opts.SetMaxReconnectInterval(maxReconnectWait)
	opts.SetConnectRetry(false)
	opts.SetKeepAlive(30 * time.Second)
	opts.SetPingTimeout(10 * time.Second)
	if p.cfg.Username != "" {
		opts.SetUsername(p.cfg.Username)
		opts.SetPassword(p.cfg.Password)
	}
	opts.SetDefaultPublishHandler(p.handleMessage)
	opts.SetOnConnectHandler(func(c mqtt.Client) {
		if !p.clientIsCurrent(gen) {
			return
		}
		p.resetSubscription()
		slog.Info("MQTT provider: 已连接", "provider", p.name)
		p.ensureSubscribed(c)
	})
	opts.SetConnectionLostHandler(func(_ mqtt.Client, err error) {
		if !p.clientIsCurrent(gen) {
			return
		}
		p.resetSubscription()
		p.recordError("连接丢失: " + err.Error())
		slog.Warn("MQTT provider: 连接丢失", "err", err)
	})
	return opts
}

func (p *MqttProvider) clientID() string {
	if p.cfg.ClientID != "" {
		return p.cfg.ClientID
	}
	if p.name == "mqtt" {
		return "chaos-share-" + p.getNodeID()
	}
	// 额外 broker 带名称后缀，避免多个 provider 连接同一 broker 时互踢
	return "chaos-share-" + p.getNodeID() + "-" + p.name
}

// watchdog 是连接保活循环。ctx 取消或 p.done 关闭时退出。
func (p *MqttProvider) watchdog(ctx context.Context) {
	slog.Info("MQTT provider: watchdog 已启动")
	defer slog.Info("MQTT provider: watchdog 已退出")

	p.tick()
	ticker := time.NewTicker(watchdogInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-p.done:
			return
		case <-ticker.C:
			p.tick()
		}
	}
}

func (p *MqttProvider) tick() {
	c := p.currentClient()
	if c == nil {
		p.rebuild("客户端未初始化")
		return
	}

	if c.IsConnectionOpen() {
		p.offlineMu.Lock()
		if !p.offlineSince.IsZero() {
			slog.Info("MQTT provider: 连接已恢复", "offline", time.Since(p.offlineSince).Round(time.Second).String())
			p.offlineSince = time.Time{}
		}
		p.offlineMu.Unlock()
		p.clearConnectToken()
		p.ensureSubscribed(c)
		return
	}

	p.offlineMu.Lock()
	if p.offlineSince.IsZero() {
		p.offlineSince = time.Now()
	}
	p.offlineMu.Unlock()

	p.tokenMu.Lock()
	tok, tokAt := p.connectToken, p.connectAt
	p.tokenMu.Unlock()
	if tok != nil {
		select {
		case <-tok.Done():
			if err := tok.Error(); err != nil {
				slog.Debug("MQTT provider: 连接尝试失败，稍后重试", "err", err)
			}
			p.clearConnectToken()
		default:
			if time.Since(tokAt) < connectStuckTTL {
				return
			}
			slog.Warn("MQTT provider: 连接尝试长时间无响应，重建客户端")
			p.rebuild("连接尝试超时")
			return
		}
	}

	if !c.IsConnected() {
		p.tryConnect(c)
		return
	}

	p.offlineMu.Lock()
	offline := p.offlineSince
	p.offlineMu.Unlock()
	if time.Since(offline) > stuckOfflineTTL {
		slog.Warn("MQTT provider: 自动重连长时间未恢复，重建客户端")
		p.rebuild("自动重连超时")
	}
}

// ---------- 入站 onMessage ----------

func (p *MqttProvider) handleMessage(_ mqtt.Client, msg mqtt.Message) {
	inner, err := Open(p.encryptKeySnapshot(), msg.Payload())
	if err != nil {
		slog.Warn("MQTT provider: 报文解密失败，已丢弃", "topic", msg.Topic(), "err", err)
		return
	}
	var wm wireMessage
	if err := json.Unmarshal(inner, &wm); err != nil {
		slog.Warn("MQTT provider: 报文解析失败，已丢弃", "topic", msg.Topic(), "err", err)
		return
	}
	if wm.ID == "" {
		slog.Warn("MQTT provider: 报文缺少 id，已丢弃", "topic", msg.Topic())
		return
	}

	// 跳过自己发的
	if wm.NodeID != "" && wm.NodeID == p.getNodeID() {
		return
	}

	channel := strings.TrimPrefix(msg.Topic(), normalizePrefix(p.cfg.Prefix))
	sm := &SharedMessage{
		MsgID:    wm.ID,
		NodeID:   wm.NodeID,
		Topic:    channel,
		Payload:  wm.Payload,
		Provider: p.Name(),
	}

	if err := p.Dispatch(context.Background(), sm); err != nil {
		slog.Error("MQTT provider: 入站消息分发失败", "err", err)
		return
	}
	slog.Info("MQTT provider: 收到对端消息", "provider", p.name, "channel", channel, "node", wm.NodeID)
}

func (p *MqttProvider) recordError(msg string) {
	p.statusMu.Lock()
	p.lastError = msg
	p.statusMu.Unlock()
}
