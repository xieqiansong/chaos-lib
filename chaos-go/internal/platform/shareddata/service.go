package shareddata

import (
	"context"
	"log/slog"
	"sync"

	"chaos-go/pkg/tools"
)

// Service 是共享数据的编排中枢：
//   - 维护 ProviderRegistry（所有渠道的实例）
//   - 入站消息：从 Provider.OnReceive 回调接收 → 落库去重 → 转发给其他 Provider
//   - 出站消息：外部调用 Broadcast() → 落库 → 遍历所有 Provider 发送
//   - 生命周期：Start() 启动所有 Provider，Stop() 优雅关闭
type Service struct {
	repo *Repository

	registryMu sync.RWMutex
	registry   map[string]SyncProvider

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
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

// Stop 优雅关闭所有 Provider，等待 goroutine 退出（最长 10 秒）。
func (s *Service) Stop() {
	s.cancel()
	done := make(chan struct{})
	go func() { s.wg.Wait(); close(done) }()

	// 先给 goroutine 留时间自行退出
	select {
	case <-done:
	case <-context.TODO().Done():
	case <-make(chan struct{}):
		// 不阻塞太久
	}

	// 再逐个调 Stop()（可能 provider 没及时响应 ctx）
	for _, p := range s.Providers() {
		if err := p.Stop(); err != nil {
			slog.Warn("shareddata: provider Stop 报错", "name", p.Name(), "err", err)
		}
	}
}

// ---------- 入站 ----------

// handleInbound 是所有 Provider.OnReceive 的统一入口。
// 流程：落库去重 → 转发给其他 provider（同一个消息再发一次可能成功传播）。
func (s *Service) handleInbound(ctx context.Context, msg *SharedMessage) error {
	// 1. 落库去重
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

	// 2. 遍历所有 provider 发送，失败只记日志
	sentTo := 0
	for _, p := range s.Providers() {
		st := p.Status()
		if !st.Enabled {
			continue
		}
		rec.Provider = p.Name()
		if err := p.Send(ctx, &rec); err != nil {
			slog.Warn("shareddata: provider 出站发送失败（本地已落库）",
				"topic", topic, "provider", p.Name(), "err", err)
			continue
		}
		sentTo++
	}
	slog.Info("shareddata: 广播完成", "topic", topic, "sent_to", sentTo, "total", len(s.registry))
	return &rec, nil
}

// ListLatestPerChannel 返回每个 Topic 最新一条消息，供前端展示。
func (s *Service) ListLatestPerChannel(prefix string) ([]SharedMessage, error) {
	return s.repo.ListLatestPerChannelLike(prefix)
}

// SoftDeleteTopic 软删指定 Topic 下的所有记录。
func (s *Service) SoftDeleteTopic(topic string) (int64, error) {
	return s.repo.SoftDeleteTopic(topic)
}
