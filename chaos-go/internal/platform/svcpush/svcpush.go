package svcpush

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"chaos-go/internal/domain/svcregistry"
	"chaos-go/internal/framework/config"
	"chaos-go/internal/platform/shareddata"
)

const (
	svcTopicPrefix = "svcreg/"
	defaultTTL     = 86400
)

// entryPayload 单条服务的载荷（数组元素）。
type entryPayload struct {
	ServiceKey   string `json:"service_key"`
	ServiceName  string `json:"service_name"`
	UnifiedPort  int    `json:"unified_port"`
	ProviderNode string `json:"provider_node"`
	InternalPort int    `json:"internal_port"`
	ForwardHost  string `json:"forward_host"`
	Status       int    `json:"status"`
}

// bundlePayload 单节点的完整载荷（一条消息包含全部服务）。
type bundlePayload struct {
	NodeID     string         `json:"node_id"`
	GeneratedAt int64         `json:"generated_at"`
	TTLSeconds int            `json:"ttl_seconds"`
	Services   []entryPayload `json:"services"`
}

// PushOne 按 provider_node 聚合，推送到 svcreg/{provider_node}（一条含该节点全部服务）。
// 权威节点代理所有 provider_node，所以按 provider_node 分组后每组只发一条。
func PushOne(changed *svcregistry.ServiceRegistry) error {
	node := changed.ProviderNode
	return PushBundleForNode(node)
}

// PushBundleForNode 推送指定 provider_node 的完整服务列表。
func PushBundleForNode(providerNode string) error {
	svc := shareddata.Default()
	if svc == nil {
		return nil
	}

	// 查这个 provider_node 的全部活跃服务
	var rows []svcregistry.ServiceRegistry
	db := config.GetDB()
	if db == nil {
		return fmt.Errorf("db unavailable")
	}
	if err := db.Where("provider_node = ? AND is_deleted = 0 AND status = 1", providerNode).Find(&rows).Error; err != nil {
		return fmt.Errorf("查询 %s 服务列表失败: %w", providerNode, err)
	}

	entries := make([]entryPayload, 0, len(rows))
	for i := range rows {
		entries = append(entries, entryPayload{
			ServiceKey:   rows[i].ServiceKey,
			ServiceName:  rows[i].ServiceName,
			UnifiedPort:  rows[i].UnifiedPort,
			ProviderNode: rows[i].ProviderNode,
			InternalPort: rows[i].InternalPort,
			ForwardHost:  rows[i].ForwardHost,
			Status:       rows[i].Status,
		})
	}

	body, err := json.Marshal(bundlePayload{
		NodeID:      providerNode,
		GeneratedAt: nowUnix(),
		TTLSeconds:  defaultTTL,
		Services:    entries,
	})
	if err != nil {
		return fmt.Errorf("序列化失败: %w", err)
	}

	channel := svcTopicPrefix + providerNode
	if _, err := svc.Broadcast(context.Background(), channel, string(body)); err != nil {
		return fmt.Errorf("广播失败: %w", err)
	}
	slog.Info("svcpush: 已推送节点服务列表", "channel", channel, "services", len(entries))
	return nil
}

// PushAll 推送所有活跃服务，按 provider_node 分组每条发 svcreg/{node}。
func PushAll() {
	svc := shareddata.Default()
	if svc == nil {
		return
	}
	rows, err := svcregistry.FindActive()
	if err != nil {
		slog.Warn("svcpush: 查询活跃服务失败", "err", err)
		return
	}

	// 去重 provider_node
	nodes := map[string]bool{}
	for i := range rows {
		nodes[rows[i].ProviderNode] = true
	}

	pushed := 0
	for node := range nodes {
		if err := PushBundleForNode(node); err != nil {
			slog.Warn("svcpush: 节点推送失败", "node", node, "err", err)
			continue
		}
		pushed++
	}
	slog.Info("svcpush: 全量推送完成", "nodes", pushed, "totalServices", len(rows))
}

// OnRegistryChange 收到 registry 变更后，只重推该 provider_node 的 bundle。
func OnRegistryChange(changed *svcregistry.ServiceRegistry, action string) {
	slog.Debug("svcpush: registry 变更", "action", action, "service_key", changed.ServiceKey, "provider_node", changed.ProviderNode)
	if err := PushOne(changed); err != nil {
		slog.Warn("svcpush: 推送变更失败", "err", err)
	}
}

func nowUnix() int64 { return time.Now().Unix() }
