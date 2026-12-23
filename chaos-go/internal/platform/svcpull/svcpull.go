package svcpull

import (
	"context"
	"log/slog"
	"strconv"
	"strings"

	"chaos-go/internal/domain/portfwd"
	"chaos-go/internal/domain/svcregistry"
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
			conns, err := portfwd.FindAllSshConns(context.Background())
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
	conns, err := portfwd.FindAllSshConns(context.Background())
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
