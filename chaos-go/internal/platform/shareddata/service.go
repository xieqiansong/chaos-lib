package shareddata

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"chaos-go/internal/framework/config"
	"chaos-go/pkg/tools"
)

// Service 是共享数据的编排中枢：
//   - 维护 ProviderRegistry（所有渠道的实例）
//   - 入站消息：从 Provider.OnReceive 回调接收 → 落库去重 → 转发给其他 Provider
//   - 出站消息：外部调用 Broadcast() → 落库 → 遍历所有 Provider 发送（支持节流）
//   - 生命周期：Start() 启动所有 Provider，Stop() 优雅关闭
type Service struct {
	repo *Repository

	registryMu sync.RWMutex
	registry   map[string]SyncProvider

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	// 节流：每个 Provider 上次 Send 成功的时间戳
	throttleMu         sync.Mutex
	lastSendByProvider map[string]time.Time
}

// NewService 构造 Service 实例。
// 调用 Register() 注入 provider，调用 Start() 启动。
func NewService(repo *Repository) *Service {
	return &Service{
		repo:     repo,
		registry: make(map[string]SyncProvider),
	}
}

// Register 向 Service 注册一个 Provider。
// 必须在 Start() 之前调用；Start 后再 Register 的 provider 需手动 StartProvider。
func (s *Service) Register(p SyncProvider) {
	s.registryMu.Lock()
	defer s.registryMu.Unlock()
	name := p.Name()
	if _, exists := s.registry[name]; exists {
		slog.Warn("shareddata: provider 名称重复，已覆盖", "name", name)
	}
	p.OnReceive(func(ctx context.Context, msg *SharedMessage) error {
		return s.handleInbound(ctx, msg)
	})
	s.registry[name] = p
	slog.Info("shareddata: provider 已注册", "name", name)
}

// Providers 返回当前所有已注册 provider 的快照（只读）。
func (s *Service) Providers() []SyncProvider {
	s.registryMu.RLock()
	defer s.registryMu.RUnlock()
	out := make([]SyncProvider, 0, len(s.registry))
	for _, p := range s.registry {
		out = append(out, p)
	}
	return out
}

// StatusMap 返回所有 provider 的健康状态。
func (s *Service) StatusMap() map[string]ProviderStatus {
	s.registryMu.RLock()
	defer s.registryMu.RUnlock()
	out := make(map[string]ProviderStatus, len(s.registry))
	for name, p := range s.registry {
		out[name] = p.Status()
	}
	return out
}

// NodeID 聚合：返回第一个 enabled provider 的 NodeID 作为本地标识。
// 所有 provider 理论上应共享同一个 NodeID（由 config 控制）。
func (s *Service) NodeID() string {
	for _, p := range s.Providers() {
		st := p.Status()
		if st.Enabled && st.NodeID != "" {
			return st.NodeID
		}
	}
	return ""
}

// ServiceNodeID 包级辅助函数：返回当前注册的第一个 enabled provider 的 NodeID。
// 用于 Provider 内部（如 Supabase tick）判断"收到的消息是不是本机自己发的"。
// 若 Service 还没 Start 完，返回 config.Shareddata.NodeID（可能为空）。
func ServiceNodeID() string {
	if defaultSvc != nil {
		return defaultSvc.NodeID()
	}
	return config.GetConfig().Shareddata.NodeID
}

// Start 启动所有已注册的 Provider。
// 每个 Provider 的 Start() 在独立 goroutine 里执行；ctx 取消时 watchdog 退出。
func (s *Service) Start() {
	s.ctx, s.cancel = context.WithCancel(context.Background())
	for _, p := range s.Providers() {
		s.startProvider(p)
	}
}

func (s *Service) startProvider(p SyncProvider) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		name := p.Name()
		if err := p.Start(s.ctx); err != nil {
			slog.Warn("shareddata: provider 启动失败", "name", name, "err", err)
			return
		}
		slog.Info("shareddata: provider 已启动", "name", name)
	}()
}

// Stop 优雅关闭所有 Provider，等待 goroutine 退出（最长 10 秒）。可重复调用。
func (s *Service) Stop() {
	if s.cancel != nil {
		s.cancel()
	} else {
		return
	}
	done := make(chan struct{})
	go func() { s.wg.Wait(); close(done) }()

	// 先给 goroutine 留时间自行退出（最长 10 秒）
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		slog.Warn("shareddata: 等待 provider 退出超时（10s），继续调用 Stop")
	}

	// 再逐个调 Stop()（可能 provider 没及时响应 ctx）
	for _, p := range s.Providers() {
		if err := p.Stop(); err != nil {
			slog.Warn("shareddata: provider Stop 报错", "name", p.Name(), "err", err)
		}
	}
}

// ---------- 入站 ----------

// Ingest 是公开的入站方法，供 HTTP Webhook 等外部通道直接投递消息。
// 自动补齐 MsgID 和 NodeID（空则兜底），Provider 固定标记为 "webhook"。
// 落库后自动通过所有 enabled provider 广播到其他节点。
func (s *Service) Ingest(ctx context.Context, topic, payload, nodeID, msgID string) (*SharedMessage, error) {
	if msgID == "" {
		msgID = tools.UUID()
	}
	if nodeID == "" {
		nodeID = s.NodeID()
		if nodeID == "" {
			nodeID = "webhook"
		}
	}
	rec, _, err := s.repo.SaveOrUpsert(nodeID, topic, payload, msgID, "webhook")
	if err != nil {
		slog.Error("shareddata: webhook 入站落库失败", "topic", topic, "err", err)
		return nil, err
	}

	sentTo, skipped := s.dispatchToProviders(ctx, &rec, false)
	slog.Info("shareddata: webhook 入站完成", "topic", topic, "sent_to", sentTo, "skipped", skipped, "total", len(s.registry))
	return &rec, nil
}

// handleInbound 是所有 Provider.OnReceive 的统一入口。
// 流程：落库去重 → 转发给其他 provider（同一个消息再发一次可能成功传播）。
func (s *Service) handleInbound(ctx context.Context, msg *SharedMessage) error {
	_, _, err := s.repo.SaveOrUpsert(msg.NodeID, msg.Topic, msg.Payload, msg.MsgID, msg.Provider)
	if err != nil {
		slog.Error("shareddata: 入站消息落库失败", "topic", msg.Topic, "err", err)
		return err
	}
	return nil
}

// ---------- 出站 ----------

// Broadcast 是外部发起广播的唯一入口。
// 流程：自动补齐 MsgID/NodeID → 落库 → 遍历所有 provider 发送。
// 某个 provider 发送失败只记日志，不影响其他 provider（降级策略）。
// 若某个 provider 被配置了节流（shareddata.providers.{name}.throttle），
// 则距上次发送间隔不足时跳过该 provider（丢弃该次，不累积）。
func (s *Service) Broadcast(ctx context.Context, topic, payload string) (*SharedMessage, error) {
	msgID := tools.UUID()
	nodeID := s.NodeID()
	if nodeID == "" {
		// 没有任何 provider 能告诉我 NodeID，用临时值兜底
		nodeID = "local-" + msgID[:8]
	}

	// 1. 落库（provider 空，稍后填充）
	rec, _, err := s.repo.SaveOrUpsert(nodeID, topic, payload, msgID, "")
	if err != nil {
		return nil, err
	}

	// 2. 遍历所有 provider 发送
	sentTo, skipped := s.dispatchToProviders(ctx, &rec, true)
	slog.Info("shareddata: 广播完成", "topic", topic, "sent_to", sentTo, "skipped", skipped, "total", len(s.registry))
	return &rec, nil
}

// dispatchToProviders 将一条已落库的消息通过所有 enabled provider 发出去。
// markProvider 控制是否反向标记本地 DB 的 provider 字段：
//   - Broadcast 需要（哪个渠道成功发出就标记哪个）
//   - Ingest 不需要（已有固定来源 "webhook"）
func (s *Service) dispatchToProviders(ctx context.Context, rec *SharedMessage, markProvider bool) (sentTo, skipped int) {
	cfg := config.GetConfig().Shareddata
	for _, p := range s.Providers() {
		st := p.Status()
		if !st.Enabled {
			continue
		}

		// 节流检查
		interval := cfg.Throttle(p.Name()).EffectiveMinInterval()
		if interval > 0 && !s.shouldSend(p.Name(), interval) {
			skipped++
			continue
		}

		outbound := *rec
		outbound.Provider = p.Name()
		if err := p.Send(ctx, &outbound); err != nil {
			slog.Warn("shareddata: provider 出站发送失败（本地已落库）",
				"topic", rec.Topic, "provider", p.Name(), "err", err)
			continue
		}
		s.markSent(p.Name())
		sentTo++

		if markProvider {
			if rec.Provider == "" {
				rec.Provider = p.Name()
			}
			// 反向标记本地 DB 的 provider 字段（保留第一个成功发出的渠道，后续不覆盖）
			if err := s.repo.MarkProvider(rec.MsgID, p.Name()); err != nil {
				slog.Debug("shareddata: MarkProvider 失败（可能已是多渠道到达覆盖）", "err", err)
			}
		}
	}
	return
}

// shouldSend 判断某个 provider 是否可以发送：
// interval<=0 表示无节流限制 → 总是返回 true
// interval>0 → 距上次发送 >= interval 才返回 true
func (s *Service) shouldSend(providerName string, intervalSec int) bool {
	if intervalSec <= 0 {
		return true
	}
	s.throttleMu.Lock()
	defer s.throttleMu.Unlock()
	if s.lastSendByProvider == nil {
		s.lastSendByProvider = make(map[string]time.Time)
	}
	last, ok := s.lastSendByProvider[providerName]
	if !ok {
		return true // 从未发过，第一次允许
	}
	return time.Since(last) >= time.Duration(intervalSec)*time.Second
}

// markSent 记录某个 provider 刚发成功的时间戳（只在 Send 成功后调）。
func (s *Service) markSent(providerName string) {
	s.throttleMu.Lock()
	defer s.throttleMu.Unlock()
	if s.lastSendByProvider == nil {
		s.lastSendByProvider = make(map[string]time.Time)
	}
	s.lastSendByProvider[providerName] = time.Now()
}

// ListLatestPerChannel 返回每个 Topic 最新一条消息，供前端展示。
func (s *Service) ListLatestPerChannel(prefix string) ([]SharedMessage, error) {
	return s.repo.ListLatestPerChannelLike(prefix)
}

// SoftDeleteTopic 软删指定 Topic 下的所有记录。
func (s *Service) SoftDeleteTopic(topic string) (int64, error) {
	return s.repo.SoftDeleteTopic(topic)
}
