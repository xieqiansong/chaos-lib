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
	"chaos-go/internal/platform/shareddata"
)

const svcTopicPrefix = "svcreg/"

type svcPayload struct {
	ServiceKey   string `json:"service_key"`
	ServiceName  string `json:"service_name"`
	UnifiedPort  int    `json:"unified_port"`
	ProviderNode string `json:"provider_node"`
	InternalPort int    `json:"internal_port"`
	Status       int    `json:"status"`
	GatewayHint  string `json:"gateway_hint"`
	TTLSeconds   int    `json:"ttl_seconds"`
}

// RunSync 是 svcpull 的主入口，被 scheduler 周期性调用。
// shareddata 可用就会跑。gateway SSH 连接自动推断，无需手动配 config。
func RunSync() {
	if shareddata.Default() == nil {
		slog.Debug("svcpull: shareddata 未启动，跳过")
		return
	}
	run()
}

// resolveGatewaySshId 推断应该用哪条 SSH 连接做跳板。
// 优先级：
//  1. 本机只有一条 SSH 连接 → 自动用它（客户端典型场景）
//  2. 本机多条 SSH 连接，但有一条 Host 能匹配 provider_node → 用它
//  3. 以上都不满足 → 返回 0, false（需用户明确区分多跳板场景）
func resolveGatewaySshId(providerNode string) (int, bool) {
	conns, err := portfwd.FindAllSshConns()
	if err != nil {
		slog.Warn("svcpull: 查询 SSH 连接列表失败", "err", err)
		return 0, false
	}
	if len(conns) == 0 {
		slog.Debug("svcpull: 本机无 SSH 连接，无法自动建转发")
		return 0, false
	}
	if len(conns) == 1 {
		slog.Info("svcpull: 自动推断跳板 SSH（本机唯一连接）",
			"sshId", conns[0].ID, "host", conns[0].Host)
		return conns[0].ID, true
	}

	// 多条：按 provider_node 后缀匹配 Host
	if providerNode != "" {
		for i := range conns {
			if hostnameMatchesProvider(conns[i].Host, providerNode) {
				slog.Info("svcpull: 自动推断跳板 SSH（按 Host 匹配）",
					"sshId", conns[i].ID, "host", conns[i].Host, "providerNode", providerNode)
				return conns[i].ID, true
			}
		}
	}

	slog.Warn("svcpull: 本机有 %d 条 SSH 连接，无法自动选择跳板", len(conns))
	return 0, false
}

// hostnameMatchesProvider 判断 SSH 连接的 Host 是否能通到 provider_node。
// provider_node 可能是 win11_hp.lan / ubuntu.lan / win11_redmi.lan 这类短名。
// 匹配逻辑：Host 包含 provider_node 的 hostname 部分（去 .lan / 去 IP 段）。
func hostnameMatchesProvider(sshHost, providerNode string) bool {
	// 直接子串包含（"192.168.1.10" 包含 "192.168" 的情况虽存在但极端，这里 hostname 场景够用）
	if strings.Contains(strings.ToLower(sshHost), strings.ToLower(providerNode)) {
		return true
	}
	// provider_node 去 .lan 后缀后再匹配（ubuntu.lan → ubuntu，SSH Host 可能是 192.168.x.x 或 ubuntu）
	short := strings.TrimSuffix(strings.ToLower(providerNode), ".lan")
	if strings.Contains(strings.ToLower(sshHost), short) {
		return true
	}
	// 反过来：SSH Host 去 .lan 后匹配 provider_node 的 hostname
	sshShort := strings.TrimSuffix(strings.ToLower(sshHost), ".lan")
	if strings.Contains(strings.ToLower(providerNode), sshShort) {
		return true
	}
	return false
}

func run() {
	db := config.GetDB()
	if db == nil {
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
		var payload svcPayload
		if err := json.Unmarshal([]byte(msg.Payload), &payload); err != nil {
			slog.Warn("svcpull: 解析消息失败", "topic", msg.Topic, "err", err)
			continue
		}

		// 自己就是提供者 → 跳过（本机直接访问 localhost:port）
		if localNodeId != "" && payload.ProviderNode == localNodeId {
			continue
		}

		if payload.Status == 0 {
			handleDisabled(&payload)
			continue
		}

		// 自动推断这条服务需要的跳板
		gatewaySshId, ok := resolveGatewaySshId(payload.ProviderNode)
		if !ok {
			continue
		}
		handleActive(&payload, gatewaySshId)
	}
}

// handleDisabled 处理 status=0 的服务：本地有对应 portfwd 则标记禁用。
func handleDisabled(p *svcPayload) {
	db := config.GetDB()
	var rule portfwd.PortForwarding
	if err := db.Where("name = ?", p.ServiceKey).First(&rule).Error; err != nil {
		return // 本地没有这条，直接跳过
	}
	if rule.Status {
		running, _ := portfwd.GlobalPortForwarder.Status(rule.ID)
		if running {
			if err := portfwd.GlobalPortForwarder.RemoveForward(rule.ID); err != nil {
				slog.Warn("svcpull: 停止旧转发失败", "service_key", p.ServiceKey, "err", err)
				return
			}
		}
		rule.Status = false
		if err := db.Save(&rule).Error; err != nil {
			slog.Error("svcpull: 禁用转发规则失败", "service_key", p.ServiceKey, "err", err)
			return
		}
		slog.Info("svcpull: 已禁用过期转发", "service_key", p.ServiceKey)
	}
}

// handleActive 处理 status=1 的服务：自动 upsert 本地 portfwd 规则。
func handleActive(p *svcPayload, gatewaySshId int) {
	db := config.GetDB()

	var rule portfwd.PortForwarding
	found := true
	if err := db.Where("name = ?", p.ServiceKey).First(&rule).Error; err != nil {
		found = false
	}

	if !found {
		// 新建
		rule = portfwd.PortForwarding{
			Name:            p.ServiceKey,
			Direction:       portfwd.DirectionLocal,
			Port:            p.UnifiedPort,
			BindAddress:     "127.0.0.1",
			TargetHost:      p.ProviderNode,
			TargetPort:      p.InternalPort,
			SshConnectionId: gatewaySshId,
			Status:          true,
			Remark:          fmt.Sprintf("[自动] %s → %s:%d", p.ServiceName, p.ProviderNode, p.InternalPort),
		}
		if err := db.Create(&rule).Error; err != nil {
			slog.Error("svcpull: 创建转发规则失败", "service_key", p.ServiceKey, "err", err)
			return
		}
		slog.Info("svcpull: 已创建转发规则",
			"service_key", p.ServiceKey, "listen", fmt.Sprintf("127.0.0.1:%d", p.UnifiedPort),
			"target", fmt.Sprintf("%s:%d", p.ProviderNode, p.InternalPort))

		// 启动转发
		conn, lerr := portfwd.FindSshConnByID(gatewaySshId)
		if lerr != nil {
			slog.Warn("svcpull: 跳板 SSH 连接不存在，转发待自愈启动", "sshId", gatewaySshId, "err", lerr)
			return
		}
		if err := portfwd.GlobalPortForwarder.AddForward(context.Background(), &rule, conn, nil); err != nil {
			slog.Warn("svcpull: 自动启动转发失败（自愈任务会重试）", "service_key", p.ServiceKey, "err", err)
		} else {
			slog.Info("svcpull: 转发已启动", "service_key", p.ServiceKey, "ruleId", rule.ID)
		}
		return
	}

	// 已存在，检查是否需要更新
	needUpdate := false
	if rule.Port != p.UnifiedPort {
		rule.Port = p.UnifiedPort
		needUpdate = true
	}
	if rule.TargetHost != p.ProviderNode {
		rule.TargetHost = p.ProviderNode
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
	if rule.Direction != portfwd.DirectionLocal {
		rule.Direction = portfwd.DirectionLocal
		needUpdate = true
	}
	if rule.Status == false {
		rule.Status = true
		needUpdate = true
	}

	if !needUpdate {
		return
	}

	// 有运行中的转发 → 先停
	running, _ := portfwd.GlobalPortForwarder.Status(rule.ID)
	if running {
		if err := portfwd.GlobalPortForwarder.RemoveForward(rule.ID); err != nil {
			slog.Warn("svcpull: 停止旧转发失败", "service_key", p.ServiceKey, "err", err)
			return
		}
	}

	if err := db.Save(&rule).Error; err != nil {
		slog.Error("svcpull: 更新转发规则失败", "service_key", p.ServiceKey, "err", err)
		return
	}
	slog.Info("svcpull: 已更新转发规则",
		"service_key", p.ServiceKey, "listen", fmt.Sprintf("%s:%d", rule.BindAddress, rule.Port),
		"target", fmt.Sprintf("%s:%d", rule.TargetHost, rule.TargetPort))

	// 重启
	if rule.Status {
		conn, lerr := portfwd.FindSshConnByID(rule.SshConnectionId)
		if lerr != nil {
			slog.Warn("svcpull: 跳板 SSH 连接不存在，转发待自愈启动", "service_key", p.ServiceKey, "err", lerr)
			return
		}
		if err := portfwd.GlobalPortForwarder.AddForward(context.Background(), &rule, conn, nil); err != nil {
			slog.Warn("svcpull: 重启转发失败（自愈任务会重试）", "service_key", p.ServiceKey, "err", err)
		} else {
			slog.Info("svcpull: 转发已重启", "service_key", p.ServiceKey, "ruleId", rule.ID)
		}
	}
}

// EnsureFollowsRegistry 确保本地的 portfwd 规则与权威 registry 一致。
// 在 svcpush.Start 的全量推送之后调用：先看 registry 里有哪些本机还没建 → 建；
// 再看 registry 里哪些 status=0 → 禁用。
// 这是对 RunSync 的补充，用于权威端（win11-hp）的启动后自检。
func EnsureFollowsRegistry() {
	localNodeId := config.GetConfig().Shareddata.NodeID

	rows, err := svcregistry.FindActive()
	if err != nil {
		slog.Warn("svcpull: 读取本地 registry 失败，跳过自检", "err", err)
		return
	}
	for i := range rows {
		if localNodeId != "" && rows[i].ProviderNode == localNodeId {
			continue
		}
		gatewayId, ok := resolveGatewaySshId(rows[i].ProviderNode)
		if !ok {
			continue
		}
		handleActive(&svcPayload{
			ServiceKey:   rows[i].ServiceKey,
			ServiceName:  rows[i].ServiceName,
			UnifiedPort:  rows[i].UnifiedPort,
			ProviderNode: rows[i].ProviderNode,
			InternalPort: rows[i].InternalPort,
			Status:       1,
		}, gatewayId)
	}
}
