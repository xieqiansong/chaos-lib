package shareddata

import (
	"context"
	"errors"
	"sync"
)

// ProviderStatus 描述单个渠道的健康状态，供 Service 层聚合后返回给前端。
type ProviderStatus struct {
	Enabled   bool   `json:"enabled"`
	Connected bool   `json:"connected"`
	Encrypt   bool   `json:"encrypt"`         // 载荷层加密（如 AES-GCM）
	LastError string `json:"last_error,omitempty"`
	NodeID    string `json:"node_id"`
	Detail    string `json:"detail,omitempty"` // 渠道专属描述（如 broker 地址、轮询间隔等）
}

// ReceiveHandler 入站消息回调，由 Service 层注入。
// Provider 收到外部消息时调用此函数，Service 层负责落库、去重、分发到其他 Provider。
type ReceiveHandler func(ctx context.Context, msg *SharedMessage) error

// SyncProvider 所有数据共享渠道的统一接口。
//
// 实现者需注意：
//   - OnReceive 可能在 Start 之前被调用，应先保存 handler，Start 后再使用
//   - Send 在 provider 未就绪时应返回 ErrNotReady，不要静默吞掉
//   - Status 需保证线程安全，可能被频繁调用
type SyncProvider interface {
	// Name 返回 provider 唯一标识，用作 Provider 字段值、日志 tag、注册 key。
	// 约定小写短名，如 "mqtt" / "webdav" / "github" / "email"。
	Name() string

	// Start 启动 provider：建立连接、开始订阅或轮询。
	// 应阻塞到就绪或 context 取消；实际长连接/轮询循环应在内部起 goroutine。
	Start(ctx context.Context) error

	// Stop 优雅停止：关闭连接、释放资源。可重复调用。
	Stop() error

	// Send 出站广播：将 SharedMessage 通过本渠道发出去。
	// Provider 内部不负责去重，Service 层保证同一条消息不会重复 Send。
	Send(ctx context.Context, msg *SharedMessage) error

	// OnReceive 注册入站消息处理器。
	// Provider 收到外部消息时必须调用此 handler；handler 为 nil 时丢弃。
	OnReceive(handler ReceiveHandler)

	// Status 返回当前健康状态，线程安全。
	Status() ProviderStatus
}

// 预定义错误
var (
	// ErrNotReady provider 尚未就绪（未 Start 或 Start 中），调用者应稍后重试或跳过。
	ErrNotReady = errors.New("shareddata: provider not ready")

	// ErrDisabled provider 配置为禁用状态。
	ErrDisabled = errors.New("shareddata: provider disabled")

	// ErrSendingTooFast 触发速率限制，调用者应退避。
	ErrSendingTooFast = errors.New("shareddata: rate limited")

	// ErrNodeIDEmpty shareddata.node_id 未配置，provider 无法运行（重启会生成不同随机值导致全网 node_id 漂移）。
	ErrNodeIDEmpty = errors.New("shareddata: node_id 未配置（shareddata.node_id），请在 config 中设置一个稳定的节点标识")
)

// BaseProvider 可选的基类，为实现者提供 handler 注册与互斥保护的通用骨架。
// 嵌入后只需要实现 Name / Start / Stop / Send / Status。
type BaseProvider struct {
	mu      sync.Mutex
	handler ReceiveHandler
}

func (b *BaseProvider) OnReceive(handler ReceiveHandler) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handler = handler
}

func (b *BaseProvider) Dispatch(ctx context.Context, msg *SharedMessage) error {
	b.mu.Lock()
	h := b.handler
	b.mu.Unlock()
	if h == nil {
		return nil
	}
	return h(ctx, msg)
}
