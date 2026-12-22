package svcpush

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"chaos-go/internal/domain/svcregistry"
	"chaos-go/internal/framework/config"
	"chaos-go/internal/platform/shareddata"
)

const (
	svcTopicPrefix = "svcreg/"
	defaultTTL     = 86400
)

// entryPayload 单条服务（数组元素）。
type entryPayload struct {
	ServiceKey   string `json:"service_key"`
	ServiceName  string `json:"service_name"`
	UnifiedPort  int    `json:"unified_port"`
	ProviderNode string `json:"provider_node"`
	InternalPort int    `json:"internal_port"`
	ExposeMode   string `json:"expose_mode"`
	ExposureNode string `json:"exposure_node"`
	ForwardHost  string `json:"forward_host"`
	GatewayHint  string `json:"gateway_hint"`
	Status       int    `json:"status"`
}

// bundlePayload 单节点（shareddata.node_id）的完整服务列表。
// 一个 node_id 只发一条，services 里装全部 provider_node 的全部活跃服务。
type bundlePayload struct {
	NodeID      string         `json:"node_id"`
	GeneratedAt int64          `json:"generated_at"`
	TTLSeconds  int            `json:"ttl_seconds"`
	Services    []entryPayload `json:"services"`
}

// PushBundleForLocalNode 推送本机（shareddata.node_id）作为权威存储的全部活跃服务。
// topic: svcreg/{localNodeId}，payload 里 services 含全部 provider_node 的全部活跃服务。
func PushBundleForLocalNode() error {
	svc := shareddata.Default()
	if svc == nil {
		return nil
	}
	return pushBundle(svc)
}

// pushBundle 用显式传入的 Service 执行实际查询、序列化与广播。
// 抽成内部函数仅为测试可注入，行为与 PushBundleForLocalNode 完全一致。
func pushBundle(svc *shareddata.Service) error {
	cfg := config.GetConfig()
	localNodeId := cfg.Shareddata.NodeID

	rows, err := svcregistry.FindActive()
	if err != nil {
		return fmt.Errorf("查询活跃服务失败: %w", err)
	}

	entries := make([]entryPayload, 0, len(rows))
	for i := range rows {
		entries = append(entries, entryPayload{
			ServiceKey:   rows[i].ServiceKey,
			ServiceName:  rows[i].ServiceName,
			UnifiedPort:  rows[i].UnifiedPort,
			ProviderNode: rows[i].ProviderNode,
			InternalPort: rows[i].InternalPort,
			ExposeMode:   rows[i].ExposeMode,
			ExposureNode: rows[i].ExposureNode,
			ForwardHost:  rows[i].ForwardHost,
			GatewayHint:  rows[i].GatewayHint,
			Status:       rows[i].Status,
		})
	}

	body, err := json.Marshal(bundlePayload{
		NodeID:      localNodeId,
		GeneratedAt: nowUnix(),
		TTLSeconds:  defaultTTL,
		Services:    entries,
	})
	if err != nil {
		return fmt.Errorf("序列化失败: %w", err)
	}

	channel := svcTopicPrefix + localNodeId
	if _, err := svc.Broadcast(context.Background(), channel, string(body)); err != nil {
		return fmt.Errorf("广播失败: %w", err)
	}
	slog.Info("svcpush: 已推送权威节点服务列表", "channel", channel, "services", len(entries))
	return nil
}

// PushAll 全量推送：本机权威存储的全部服务 → 一条 bundle。
// 串行化执行：定时任务与变更触发的推送共用同一把锁，避免并发写 shared_messages。
func PushAll() {
	pushMu.Lock()
	defer pushMu.Unlock()
	if err := PushBundleForLocalNode(); err != nil {
		slog.Warn("svcpush: 全量推送失败", "err", err)
	}
}

// OnRegistryChange registry 任意变更后，异步重推整条 bundle。
// 不能同步推送：推送链路会写 shared_messages，而变更请求可能仍在事务上下文里，
// SQLite 单写锁下会互等；网络 IO 也不应该阻塞接口响应。
// 用单协程 + 1 容量信号合并短时间内的多次变更，避免并发推送乱序或堆积 goroutine。
func OnRegistryChange(changed *svcregistry.ServiceRegistry, action string) {
	slog.Debug("svcpush: registry 变更，排队重推整条 bundle",
		"action", action, "service_key", changed.ServiceKey)
	triggerPush()
}

var (
	pushOnce   sync.Once
	pushSignal = make(chan struct{}, 1)
	pushMu     sync.Mutex
)

func triggerPush() {
	pushOnce.Do(func() { go pushLoop() })
	select {
	case pushSignal <- struct{}{}:
	default: // 已有待处理信号，本次变更合并进那一轮推送
	}
}

func pushLoop() {
	for range pushSignal {
		func() {
			defer func() {
				if r := recover(); r != nil {
					slog.Error("svcpush: 推送 panic", "panic", r)
				}
			}()
			PushAll()
		}()
	}
}

func nowUnix() int64 { return time.Now().Unix() }
