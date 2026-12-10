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
func PushAll() {
	if err := PushBundleForLocalNode(); err != nil {
		slog.Warn("svcpush: 全量推送失败", "err", err)
	}
}

// OnRegistryChange registry 任意变更后，重推整条 bundle。
func OnRegistryChange(changed *svcregistry.ServiceRegistry, action string) {
	slog.Debug("svcpush: registry 变更，重推整条 bundle",
		"action", action, "service_key", changed.ServiceKey)
	if err := PushBundleForLocalNode(); err != nil {
		slog.Warn("svcpush: 推送变更失败", "err", err)
	}
}

func nowUnix() int64 { return time.Now().Unix() }
