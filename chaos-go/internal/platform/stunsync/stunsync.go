package stunsync

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"chaos-go/internal/framework/config"
	"chaos-go/internal/platform/shareddata"
	"chaos-go/pkg/tools"
)

const (
	stunAPIBase = "http://localhost:16601/api/stunrulelist"
	stunPrefix  = "stun/"
)

type stunRuleListResp struct {
	ModuleEnable bool              `json:"ModuleEnable"`
	List         []json.RawMessage `json:"list"`
}

type stunRule struct {
	Enable         bool     `json:"Enable"`
	Name           string   `json:"Name"`
	TargetAddrList []string `json:"TargetAddrList"`
	PublicAddr     string   `json:"PublicAddr"`
}

// stunEntry 单条规则（bundle 数组元素）。
type stunEntry struct {
	Name       string `json:"Name"`
	TargetHost string `json:"TargetHost"`
	TargetPort string `json:"TargetPort"`
	PublicHost string `json:"PublicHost"`
	PublicPort string `json:"PublicPort"`
}

// stunBundle 单节点（shareddata.node_id）的全部 STUN 规则。
// 一个 node_id 只发一条，entries 里装全部规则。
type stunBundle struct {
	NodeID      string      `json:"node_id"`
	GeneratedAt int64       `json:"generated_at"`
	TTLSeconds  int         `json:"ttl_seconds"`
	Rules       []stunEntry `json:"rules"`
}

func splitHostPort(addr string) (string, string) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr, ""
	}
	return host, port
}

func RunSync() {
	if !enabled() {
		slog.Debug("stun 规则同步跳过", "reason", "未启用（需 shareddata Service 可用且配置 LUCKY_OPEN_TOKEN）")
		return
	}
	run()
}

func enabled() bool {
	cfg := config.GetConfig()
	return cfg.Lucky.OpenToken != "" && shareddata.Default() != nil
}

var httpDo = tools.HTTPDo

func run() {
	svc := shareddata.Default()
	if svc == nil {
		slog.Warn("shareddata Service 未启动，stun 规则同步跳过")
		return
	}
	runWith(svc)
}

// runWith 使用显式传入的 Service 执行拉取、解析与广播。
// 抽成内部函数仅为测试可注入，行为与 run 完全一致。
func runWith(svc *shareddata.Service) {
	cfg := config.GetConfig()

	url := fmt.Sprintf("%s?openToken=%s", stunAPIBase, cfg.Lucky.OpenToken)
	status, body, err := httpDo(http.MethodGet, url, nil, nil)
	if err != nil {
		slog.Error("获取 stun 规则列表失败", "err", err)
		return
	}
	if status != http.StatusOK {
		slog.Warn("获取 stun 规则列表返回非 200", "status", status)
		return
	}

	var resp stunRuleListResp
	if err := json.Unmarshal(body, &resp); err != nil {
		slog.Error("解析 stun 规则列表失败", "err", err)
		return
	}

	localNodeId := cfg.Shareddata.NodeID

	entries := parseStunEntries(resp.List)

	body2, err := json.Marshal(stunBundle{
		NodeID:      localNodeId,
		GeneratedAt: time.Now().Unix(),
		TTLSeconds:  3600,
		Rules:       entries,
	})
	if err != nil {
		slog.Error("STUN bundle 序列化失败", "err", err)
		return
	}

	channel := stunPrefix + localNodeId
	if _, err := svc.Broadcast(context.Background(), channel, string(body2)); err != nil {
		slog.Error("STUN bundle 广播失败", "channel", channel, "err", err)
		return
	}
	slog.Info("stun bundle 已推送", "channel", channel, "rules", len(entries))
}

// parseStunEntries 从 Lucky 返回的原始规则列表中筛出启用且公网地址完整的规则。
func parseStunEntries(rawList []json.RawMessage) []stunEntry {
	entries := make([]stunEntry, 0, len(rawList))
	for _, raw := range rawList {
		var rule stunRule
		if e := json.Unmarshal(raw, &rule); e != nil || rule.Name == "" {
			slog.Warn("stun 规则缺少 Name，跳过", "err", e)
			continue
		}
		if !rule.Enable {
			continue
		}

		targetHost, targetPort := "", ""
		if len(rule.TargetAddrList) > 0 {
			targetHost, targetPort = splitHostPort(rule.TargetAddrList[0])
		}
		publicHost, publicPort := splitHostPort(rule.PublicAddr)
		if publicHost == "" || publicPort == "" {
			slog.Debug("stun 规则 PublicHost/PublicPort 为空，跳过", "name", rule.Name, "publicAddr", rule.PublicAddr)
			continue
		}

		entries = append(entries, stunEntry{
			Name:       rule.Name,
			TargetHost: targetHost,
			TargetPort: targetPort,
			PublicHost: publicHost,
			PublicPort: publicPort,
		})
	}
	return entries
}
