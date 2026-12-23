package svcpull

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"chaos-go/internal/domain/portfwd"
	"chaos-go/internal/domain/svcregistry"
	"chaos-go/internal/framework/config"
	"chaos-go/internal/platform/daemon"
	"chaos-go/internal/platform/shareddata"
)

func run() {
	if !dbAvailable() {
		return
	}
	cfg := config.GetConfig()
	localNodeId := cfg.Shareddata.NodeID

	svc := shareddata.Default()
	msgs, err := svc.ListLatestPerChannel(svcTopicPrefix)
	if err != nil {
		slog.Error("svcpull: 读取 SVCEG 消息失败", "err", err)
		return
	}
	slog.Debug("svcpull: 开始同步服务注册", "topics", len(msgs))

	for _, msg := range msgs {
		var bundle svcBundle
		if err := json.Unmarshal([]byte(msg.Payload), &bundle); err != nil {
			slog.Warn("svcpull: 解析 bundle 失败", "topic", msg.Topic, "err", err)
			continue
		}

		// 发布者：payload 里的 node_id 优先，缺失时回退到 topic 后缀。
		publisher := bundle.NodeID
		if publisher == "" {
			publisher = strings.TrimPrefix(msg.Topic, svcTopicPrefix)
		}
		// 空报文（无生成时间且无数据）跳过，避免误触发清理。
		if publisher == "" || (bundle.GeneratedAt == 0 && len(bundle.Services) == 0) {
			continue
		}

		source := portfwd.ServiceRegistrySource(publisher)
		keep := make([]string, 0, len(bundle.Services))
		for i := range bundle.Services {
			e := &bundle.Services[i]

			// local 模式：服务就在本机 → 直接访问，不建隧道；
			// remote 模式：只有 exposure_node 本机建 ssh -R，其他节点不留规则。
			direction := directionForMode(e.ExposeMode)
			isProvider := localNodeId != "" && e.ProviderNode == localNodeId
			isExposure := localNodeId != "" && e.ExposureNode == localNodeId
			if direction == portfwd.DirectionRemote && strings.TrimSpace(e.ExposureNode) == "" {
				slog.Warn("svcpull: remote 条目缺少 exposure_node，跳过",
					"service_key", e.ServiceKey, "publisher", publisher)
				continue
			}
			if (direction == portfwd.DirectionLocal && isProvider) ||
				(direction == portfwd.DirectionRemote && !isExposure) {
				continue
			}

			// 只把本机需要保留的条目纳入 keep，其余旧规则交给 PruneAutoForwards 清理。
			keep = append(keep, e.ServiceKey)

			if e.Status == 0 {
				handleDisabled(e)
				continue
			}

			// 自动推断这条服务需要的跳板
			gatewaySshId, ok := resolveGatewaySshIdFor(e, direction)
			if !ok {
				continue
			}
			handleActive(e, gatewaySshId, source)
		}

		// 注册表中已删除 / 不适用于本节点的条目 → 清理该发布者来源的自动转发
		removed, err := portfwd.PruneAutoForwards(context.Background(), source, keep)
		if err != nil {
			slog.Warn("svcpull: 清理过期自动转发失败", "source", source, "err", err)
			continue
		}
		if removed > 0 {
			slog.Info("svcpull: 已清理注册表删除的自动转发", "source", source, "count", removed)
		}
	}
}

// handleDisabled 处理 status=0 的服务：本地有对应 portfwd 则标记禁用。
func handleDisabled(p *svcEntry) {
	rule, found := findForwardByName(p.ServiceKey)
	if !found || !rule.Status {
		return
	}
	rule.Status = false
	if err := saveForward(rule); err != nil {
		slog.Error("svcpull: 禁用转发规则失败", "service_key", p.ServiceKey, "err", err)
		return
	}
	slog.Info("svcpull: 已禁用过期转发", "service_key", p.ServiceKey)

	// daemon enabled: reconcile picks up disabled rule from DB; legacy: stop in-process forwarder
	if daemon.GlobalClient != nil {
		daemon.DoSync()
	} else if running, _ := portfwd.GlobalPortForwarder.Status(rule.ID); running {
		if err := portfwd.GlobalPortForwarder.RemoveForward(rule.ID); err != nil {
			slog.Warn("svcpull: 停止旧转发失败", "service_key", p.ServiceKey, "err", err)
		}
	}
}

// handleActive 处理 status=1 的服务：自动 upsert 本地 portfwd 规则。
func handleActive(p *svcEntry, gatewaySshId int, source string) {
	localNodeId := config.GetConfig().Shareddata.NodeID
	targetHost := ResolveTargetHost(p.ProviderNode, p.ForwardHost, localNodeId)
	direction := directionForMode(p.ExposeMode)
	bindAddress := bindAddressForMode(direction)

	rule, found := findForwardByName(p.ServiceKey)
	if !found {
		// 新建：默认不自动启动，由用户手动开启（或自愈任务拉起）
		newRule := portfwd.PortForwarding{
			Name:            p.ServiceKey,
			Direction:       direction,
			Port:            p.UnifiedPort,
			BindAddress:     bindAddress,
			TargetHost:      targetHost,
			TargetPort:      p.InternalPort,
			SshConnectionId: gatewaySshId,
			Status:          false,
			Source:          source,
			Remark:          fmt.Sprintf("[自动] %s → %s:%d", p.ServiceName, targetHost, p.InternalPort),
		}
		if err := createForward(&newRule); err != nil {
			slog.Error("svcpull: 创建转发规则失败", "service_key", p.ServiceKey, "err", err)
			return
		}
		slog.Info("svcpull: 已创建转发规则（未启动）",
			"service_key", p.ServiceKey, "direction", direction,
			"listen", fmt.Sprintf("%s:%d", bindAddress, p.UnifiedPort),
			"target", fmt.Sprintf("%s:%d", targetHost, p.InternalPort))
		return
	}

	// 已存在，认领来源标记（手动规则保持 manual，避免注册表删除时误删）；不动 Status，保持用户原样
	sourceChanged := false
	if rule.Source != source && shouldAdoptRegistrySource(rule) {
		rule.Source = source
		sourceChanged = true
	}

	needUpdate := false
	if rule.Port != p.UnifiedPort {
		rule.Port = p.UnifiedPort
		needUpdate = true
	}
	if rule.TargetHost != targetHost {
		rule.TargetHost = targetHost
		needUpdate = true
	}
	if rule.TargetPort != p.InternalPort {
		rule.TargetPort = p.InternalPort
		needUpdate = true
	}
	if rule.SshConnectionId != gatewaySshId {
		rule.SshConnectionId = gatewaySshId
		needUpdate = true
	}
	if rule.Direction != direction {
		rule.Direction = direction
		rule.BindAddress = bindAddress
		needUpdate = true
	} else if strings.TrimSpace(rule.BindAddress) != bindAddress {
		// 自动来源规则强制对齐监听地址（local/direct=0.0.0.0 全网卡；remote=127.0.0.1 仅本机）
		rule.BindAddress = bindAddress
		needUpdate = true
	}

	if !needUpdate {
		if sourceChanged {
			if err := updateForwardSource(rule, rule.Source); err != nil {
				slog.Warn("svcpull: 更新规则来源失败", "service_key", p.ServiceKey, "err", err)
			}
		}
		return
	}

	if err := saveForward(rule); err != nil {
		slog.Error("svcpull: 更新转发规则失败", "service_key", p.ServiceKey, "err", err)
		return
	}
	slog.Info("svcpull: 已更新转发规则",
		"service_key", p.ServiceKey, "listen", fmt.Sprintf("%s:%d", rule.BindAddress, rule.Port),
		"target", fmt.Sprintf("%s:%d", rule.TargetHost, rule.TargetPort))

	// daemon enabled: reconcile handles teardown + restart; legacy: directly mutate
	if daemon.GlobalClient != nil {
		daemon.DoSync()
		return
	}

	// legacy path: stop old → restart
	running, _ := portfwd.GlobalPortForwarder.Status(rule.ID)
	if running {
		if err := portfwd.GlobalPortForwarder.RemoveForward(rule.ID); err != nil {
			slog.Warn("svcpull: 停止旧转发失败", "service_key", p.ServiceKey, "err", err)
			return
		}
	}
	if rule.Status {
		conn, lerr := portfwd.FindSshConnByID(context.Background(), rule.SshConnectionId)
		if lerr != nil {
			slog.Warn("svcpull: 跳板 SSH 连接不存在，转发待自愈启动", "service_key", p.ServiceKey, "err", lerr)
			return
		}
		if err := portfwd.GlobalPortForwarder.AddForward(context.Background(), rule, conn, nil); err != nil {
			slog.Warn("svcpull: 重启转发失败（自愈任务会重试）", "service_key", p.ServiceKey, "err", err)
		} else {
			slog.Info("svcpull: 转发已重启", "service_key", p.ServiceKey, "ruleId", rule.ID)
		}
	}
}

// shouldAdoptRegistrySource 判断已有规则是否可被注册表同步认领来源。
// 手动创建（source=manual 且不带自动备注）的规则不认领，避免注册表删除时误删用户数据。
func shouldAdoptRegistrySource(rule *portfwd.PortForwarding) bool {
	if rule.Source == "" || strings.HasPrefix(rule.Source, portfwd.SourceServiceRegistryPrefix) {
		return true
	}
	return strings.HasPrefix(strings.TrimSpace(rule.Remark), "[自动]")
}

// EnsureFollowsRegistry 确保本地的 portfwd 规则与权威 registry 一致。
// 在 svcpush.Start 的全量推送之后调用：先看 registry 里有哪些本机还没建 → 建；
// 再看 registry 里哪些 status=0 → 禁用。
// 这是对 RunSync 的补充，用于权威端（win11-hp）的启动后自检。
func EnsureFollowsRegistry() {
	localNodeId := config.GetConfig().Shareddata.NodeID
	source := portfwd.ServiceRegistrySource(localNodeId)

	rows, err := svcregistry.FindActive()
	if err != nil {
		slog.Warn("svcpull: 读取本地 registry 失败，跳过自检", "err", err)
		return
	}
	for i := range rows {
		direction := directionForMode(rows[i].ExposeMode)
		isProvider := localNodeId != "" && rows[i].ProviderNode == localNodeId
		isExposure := localNodeId != "" && rows[i].ExposureNode == localNodeId
		if (direction == portfwd.DirectionLocal && isProvider) ||
			(direction == portfwd.DirectionRemote && !isExposure) {
			continue
		}
		entry := &svcEntry{
			ServiceKey:   rows[i].ServiceKey,
			ServiceName:  rows[i].ServiceName,
			UnifiedPort:  rows[i].UnifiedPort,
			ProviderNode: rows[i].ProviderNode,
			InternalPort: rows[i].InternalPort,
			ExposeMode:   rows[i].ExposeMode,
			ExposureNode: rows[i].ExposureNode,
			ForwardHost:  rows[i].ForwardHost,
			GatewayHint:  rows[i].GatewayHint,
			Status:       1,
		}
		gatewayId, ok := resolveGatewaySshIdFor(entry, direction)
		if !ok {
			continue
		}
		handleActive(entry, gatewayId, source)
	}
}
