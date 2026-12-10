package svcpush

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"chaos-go/internal/platform/shareddata"
	"chaos-go/internal/domain/svcregistry"
)

const (
	svcTopicChannel = "svcreg"
	defaultTTL      = 86400
)

type svcPayload struct {
	ServiceKey   string `json:"service_key"`
	ServiceName  string `json:"service_name"`
	UnifiedPort  int    `json:"unified_port"`
	ProviderNode string `json:"provider_node"`
	InternalPort int    `json:"internal_port"`
	ForwardHost  string `json:"forward_host"`
	Status       int    `json:"status"`
	GatewayHint  string `json:"gateway_hint"`
	TTLSeconds   int    `json:"ttl_seconds"`
}

// PushOne 将单条 service registry 推送到 shareddata。
func PushOne(row *svcregistry.ServiceRegistry) error {
	svc := shareddata.Default()
	if svc == nil {
		slog.Warn("svcpush: shareddata Service 未启动，跳过推送", "service_key", row.ServiceKey)
		return nil
	}

	payload := svcPayload{
		ServiceKey:   row.ServiceKey,
		ServiceName:  row.ServiceName,
		UnifiedPort:  row.UnifiedPort,
		ProviderNode: row.ProviderNode,
		InternalPort: row.InternalPort,
		ForwardHost:  row.ForwardHost,
		Status:       row.Status,
		GatewayHint:  row.GatewayHint,
		TTLSeconds:   defaultTTL,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("序列化 service payload 失败: %w", err)
	}

	channel := fmt.Sprintf("%s/%s/%s", svcTopicChannel, row.ProviderNode, row.ServiceKey)
	if _, err := svc.Broadcast(context.Background(), channel, string(body)); err != nil {
		return fmt.Errorf("广播失败: %w", err)
	}
	slog.Info("svcpush: 已推送服务注册变更", "channel", channel, "status", row.Status)
	return nil
}

// PushAll 推送所有生效的服务注册（启动时调用，让客户端补全缺失配置）。
func PushAll() {
	svc := shareddata.Default()
	if svc == nil {
		slog.Debug("svcpush: shareddata Service 未启动，跳过全量推送")
		return
	}

	rows, err := svcregistry.FindActive()
	if err != nil {
		slog.Warn("svcpush: 查询活跃服务失败", "err", err)
		return
	}

	sent := 0
	for i := range rows {
		if err := PushOne(&rows[i]); err != nil {
			slog.Warn("svcpush: 单条推送失败", "service_key", rows[i].ServiceKey, "err", err)
			continue
		}
		sent++
	}
	slog.Info("svcpush: 全量推送完成", "total", len(rows), "sent", sent)
}

// OnRegistryChange 是 svcregistry domain 层变更后的回调函数。
// 被注入到 svcregistry.OnServiceChanged，实现 domain → platform 的解耦调用。
func OnRegistryChange(row *svcregistry.ServiceRegistry, action string) {
	slog.Debug("svcpush: 收到 service registry 变更事件",
		"action", action, "service_key", row.ServiceKey)
	if err := PushOne(row); err != nil {
		slog.Warn("svcpush: 推送变更失败", "action", action, "service_key", row.ServiceKey, "err", err)
	}
}
