package stunsync

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"chaos-go/internal/framework/config"
	"chaos-go/internal/platform/shareddata"
	"chaos-go/pkg/tools"
)

const (
	stunAPIBase = "http://localhost:16601/api/stunrulelist"

	stunTopicChannel = "stun"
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

type stunRuleTrim struct {
	Name       string `json:"Name"`
	TargetHost string `json:"TargetHost"`
	TargetPort string `json:"TargetPort"`
	PublicHost string `json:"PublicHost"`
	PublicPort string `json:"PublicPort"`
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

func run() {
	svc := shareddata.Default()
	if svc == nil {
		slog.Warn("shareddata Service 未启动，stun 规则同步跳过")
		return
	}

	cfg := config.GetConfig()

	url := fmt.Sprintf("%s?openToken=%s", stunAPIBase, cfg.Lucky.OpenToken)
	status, body, err := tools.HTTPDo(http.MethodGet, url, nil, nil)
	if err != nil {
		slog.Error("获取 stun 规则列表失败", "err", err)
		return
	}
	if status != http.StatusOK {
		slog.Warn("获取 stun 规则列表返回非 200", "status", status)
		return
	}

	host, err := os.Hostname()
	if err != nil {
		slog.Error("获取主机名失败", "err", err)
		return
	}

	var resp stunRuleListResp
	if err := json.Unmarshal(body, &resp); err != nil {
		slog.Error("解析 stun 规则列表失败", "err", err)
		return
	}

	sent := 0
	for _, raw := range resp.List {
		var rule stunRule
		if e := json.Unmarshal(raw, &rule); e != nil || rule.Name == "" {
			slog.Warn("stun 规则缺少 Name，跳过", "err", e)
			continue
		}

		if !rule.Enable {
			continue
		}

		var targetHost, targetPort, publicHost, publicPort string
		if len(rule.TargetAddrList) > 0 {
			targetHost, targetPort = splitHostPort(rule.TargetAddrList[0])
		}
		publicHost, publicPort = splitHostPort(rule.PublicAddr)

		if publicHost == "" || publicPort == "" {
			slog.Debug("stun 规则 PublicHost/PublicPort 为空，跳过", "name", rule.Name, "publicAddr", rule.PublicAddr)
			continue
		}

		trimPayload, e := json.Marshal(stunRuleTrim{
			Name:       rule.Name,
			TargetHost: targetHost,
			TargetPort: targetPort,
			PublicHost: publicHost,
			PublicPort: publicPort,
		})
		if e != nil {
			slog.Warn("stun 规则精简序列化失败，跳过", "name", rule.Name, "err", e)
			continue
		}

		// channel 不带前缀，shareddata 的 provider 内部会自动加（MQTT 用 prefix，Supabase 不用）
		channel := fmt.Sprintf("%s/%s/%s", stunTopicChannel, host, rule.Name)
		if _, err := svc.Broadcast(context.Background(), channel, string(trimPayload)); err != nil {
			slog.Warn("stun 规则广播失败", "channel", channel, "err", err)
			continue
		}
		sent++
	}
	if sent > 0 {
		slog.Debug("stun 规则列表已拆分广播", "topic", stunTopicChannel+"/"+host+"/*", "total", len(resp.List), "sent", sent)
	}

	// 避免短时间内密集发消息导致 broker 压力
	time.Sleep(100 * time.Millisecond * time.Duration(sent))
}
