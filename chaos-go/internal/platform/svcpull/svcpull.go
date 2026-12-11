package svcpull

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"chaos-go/internal/domain/portfwd"
	"chaos-go/internal/domain/svcregistry"
	"chaos-go/internal/framework/config"
	"chaos-go/internal/platform/daemon"
	"chaos-go/internal/platform/shareddata"
)

const svcTopicPrefix = "svcreg/"

// svcEntry 单条服务（bundle 里的元素）。
type svcEntry struct {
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

// svcBundle 单节点的完整服务列表（一条消息）。
type svcBundle struct {
	NodeID      string     `json:"node_id"`
	GeneratedAt int64      `json:"generated_at"`
	TTLSeconds  int        `json:"ttl_seconds"`
	Services    []svcEntry `json:"services"`
}

// ResolveTargetHost 推断 SSH 转发的 TargetHost。
// local 模式下是跳板机视角的访问地址；remote 模式在暴露节点创建，是暴露节点视角的访问地址。
// forward_host 显式值优先；空值时按 provider_node 推断：
//
//	provider_node == 本机 node_id → localhost（跳板机就是 provider 自己）
//	否则用 provider_node（跳板机能直连 provider）
func ResolveTargetHost(providerNode, forwardHost, localNodeId string) string {
	if forwardHost != "" {
		return forwardHost
	}
	if localNodeId != "" && providerNode == localNodeId {
		return "localhost"
	}
	return providerNode
}

// normalizeExposeMode 归一化暴露方式，空值和未知值按本地转发处理。
func normalizeExposeMode(mode string) string {
	if strings.EqualFold(strings.TrimSpace(mode), svcregistry.ExposeModeRemote) {
		return svcregistry.ExposeModeRemote
	}
	return svcregistry.ExposeModeLocal
}

// directionForMode 暴露方式 → portfwd 转发方向。
func directionForMode(mode string) string {
	if normalizeExposeMode(mode) == svcregistry.ExposeModeRemote {
		return portfwd.DirectionRemote
	}
	return portfwd.DirectionLocal
}

// bindAddressForMode 自动规则的监听地址：本地转发只听 loopback；远程转发暴露到 SSH 服务器所有网卡。
func bindAddressForMode(direction string) string {
	switch direction {
	case portfwd.DirectionRemote:
		return portfwd.DefaultRemoteBindAddress
	case portfwd.DirectionDirect:
		return portfwd.DefaultDirectBindAddress
	default:
		return portfwd.DefaultLocalBindAddress
	}
}

// resolveGatewaySshIdFor 选择隧道使用的 SSH 连接。
// remote 模式优先匹配 gateway_hint（Name / Host）；provider_node 是服务地址而非节点标识，
// 不能用来挑跳板，未配置或未匹配时按“本机唯一连接 / 唯一跳板”自动推断。
func resolveGatewaySshIdFor(e *svcEntry, direction string) (int, bool) {
	if direction == portfwd.DirectionRemote {
		if hint := strings.TrimSpace(e.GatewayHint); hint != "" {
			conns, err := portfwd.FindAllSshConns()
			if err != nil {
				slog.Warn("svcpull: 查询 SSH 连接列表失败", "err", err)
			} else {
				for i := range conns {
					if sshConnMatchesProvider(&conns[i], hint) {
						slog.Info("svcpull: 按 gateway_hint 选择 SSH 连接",
							"sshId", conns[i].ID, "name", conns[i].Name, "host", conns[i].Host, "hint", hint)
						return conns[i].ID, true
					}
				}
				slog.Warn("svcpull: gateway_hint 未匹配到 SSH 连接，回退自动推断", "hint", hint)
			}
		}
		return resolveGatewaySshId("")
	}
	return resolveGatewaySshId(e.ProviderNode)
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
//  1. 本机只有一条 SSH 连接 → 直接用（客户端典型场景）
//  2. 多条 SSH 连接，按 provider_node 匹配 SSH 的 Name 或 Host（Name 优先，语义更明确）
//  3. 多条 SSH 连接，过滤掉明显不是跳板的（不匹配任何常见跳板节点名），剩下唯一一条 → 用它
//  4. 以上都不满足 → 返回 0, false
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
			"sshId", conns[0].ID, "name", conns[0].Name, "host", conns[0].Host)
		return conns[0].ID, true
	}

	// 2. 多条：按 provider_node 匹配 SSH Name 或 Host
	if providerNode != "" {
		for i := range conns {
			if sshConnMatchesProvider(&conns[i], providerNode) {
				slog.Info("svcpull: 自动推断跳板 SSH（匹配 Name/Host）",
					"sshId", conns[i].ID, "name", conns[i].Name, "host", conns[i].Host,
					"providerNode", providerNode)
				return conns[i].ID, true
			}
		}
	}

	// 3. 多条：Host=localhost 的 SSH 是"万能跳板"（通过端口转发间接到达 win11-hp），能通所有节点
	if providerNode != "" {
		for i := range conns {
			if conns[i].Host == "localhost" || strings.HasPrefix(conns[i].Host, "127.") {
				slog.Info("svcpull: 自动推断跳板 SSH（万能跳板 Host=localhost）",
					"sshId", conns[i].ID, "name", conns[i].Name,
					"providerNode", providerNode)
				return conns[i].ID, true
			}
		}
	}

	// 4. 多条：过滤掉明显不是跳板的，剩下唯一一条就用
	// 规则：Name 里包含 "lan" 的通常是跳板/跳板可达的节点；Host 是内网 IP 的也是跳板
	var jumper []portfwd.SshConnection
	for i := range conns {
		if isLikelyJumper(&conns[i]) {
			jumper = append(jumper, conns[i])
		}
	}
	if len(jumper) == 1 {
		slog.Info("svcpull: 自动推断跳板 SSH（过滤后唯一跳板）",
			"sshId", jumper[0].ID, "name", jumper[0].Name, "host", jumper[0].Host,
			"providerNode", providerNode)
		return jumper[0].ID, true
	}

	slog.Warn("svcpull: 无法自动选择跳板", "sshConns", len(conns))
	return 0, false
}

// sshConnMatchesProvider 判断 SSH 连接是否能通到 provider_node。
// 同时匹配 SSH 的 Name（语义标识）和 Host（实际地址）。
func sshConnMatchesProvider(conn *portfwd.SshConnection, providerNode string) bool {
	provider := strings.ToLower(strings.TrimSuffix(providerNode, ".lan"))
	// 匹配 Name
	if strings.Contains(strings.ToLower(conn.Name), provider) {
		return true
	}
	// 匹配 Host
	if hostnameMatchesProvider(conn.Host, providerNode) {
		return true
	}
	return false
}

// hostnameMatchesProvider 判断 SSH 连接的 Host 是否能通到 provider_node。
func hostnameMatchesProvider(sshHost, providerNode string) bool {
	if sshHost == "" || providerNode == "" {
		return false
	}
	sshLower := strings.ToLower(sshHost)
	providerLower := strings.ToLower(providerNode)
	// 直接子串包含
	if strings.Contains(sshLower, providerLower) || strings.Contains(providerLower, sshLower) {
		return true
	}
	// 两边都去 .lan 后再比
	sshShort := strings.TrimSuffix(sshLower, ".lan")
	providerShort := strings.TrimSuffix(providerLower, ".lan")
	if strings.Contains(sshShort, providerShort) || strings.Contains(providerShort, sshShort) {
		return true
	}
	return false
}

// isLikelyJumper 判断一条 SSH 连接是否像"跳板"（能到达多个内部节点）。
// 启发式：
//   - Name 包含 "lan"（典型局域网节点命名）
//   - Host 是 localhost/127.0.0.1（间接通过端口转发到达跳板）
//   - Host 是内网 IP (192.168.x.x / 10.x.x.x / 172.16-31.x.x)
func isLikelyJumper(conn *portfwd.SshConnection) bool {
	name := strings.ToLower(conn.Name)
	host := strings.ToLower(conn.Host)
	if strings.Contains(name, ".lan") || strings.Contains(name, "lan") {
		return true
	}
	if host == "localhost" || strings.HasPrefix(host, "127.") {
		return true
	}
	if strings.HasPrefix(host, "192.168.") || strings.HasPrefix(host, "10.") {
		return true
	}
	// 172.16.0.0/12
	if strings.HasPrefix(host, "172.") {
		parts := strings.Split(host, ".")
		if len(parts) >= 2 {
			if p, err := strconv.Atoi(parts[1]); err == nil && p >= 16 && p <= 31 {
				return true
			}
		}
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
		removed, err := portfwd.PruneAutoForwards(source, keep)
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
	db := config.GetDB()
	var rule portfwd.PortForwarding
	if err := db.Where("name = ?", p.ServiceKey).First(&rule).Error; err != nil {
		return // 本地没有这条，直接跳过
	}
	if !rule.Status {
		return
	}
	rule.Status = false
	if err := db.Save(&rule).Error; err != nil {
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
	db := config.GetDB()
	localNodeId := config.GetConfig().Shareddata.NodeID
	targetHost := ResolveTargetHost(p.ProviderNode, p.ForwardHost, localNodeId)
	direction := directionForMode(p.ExposeMode)
	bindAddress := bindAddressForMode(direction)

	var rule portfwd.PortForwarding
	found := true
	if err := db.Where("name = ?", p.ServiceKey).First(&rule).Error; err != nil {
		found = false
	}

	if !found {
		// 新建：默认不自动启动，由用户手动开启（或自愈任务拉起）
		rule = portfwd.PortForwarding{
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
		if err := db.Create(&rule).Error; err != nil {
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
	if rule.Source != source && shouldAdoptRegistrySource(&rule) {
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
			if err := db.Model(&rule).Update("source", rule.Source).Error; err != nil {
				slog.Warn("svcpull: 更新规则来源失败", "service_key", p.ServiceKey, "err", err)
			}
		}
		return
	}

	if err := db.Save(&rule).Error; err != nil {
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
