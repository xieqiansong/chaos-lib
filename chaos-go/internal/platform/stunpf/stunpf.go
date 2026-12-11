package stunpf

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"chaos-go/internal/domain/portfwd"
	"chaos-go/internal/framework/config"
	"chaos-go/internal/platform/daemon"
	"chaos-go/internal/platform/shareddata"
)

const stunPrefix = "stun/"

// stunEntry bundle 里单条规则。
type stunEntry struct {
	Name       string `json:"Name"`
	TargetHost string `json:"TargetHost"`
	TargetPort string `json:"TargetPort"`
	PublicHost string `json:"PublicHost"`
	PublicPort string `json:"PublicPort"`
}

// stunBundle 一条消息装整节点全部 STUN 规则。
type stunBundle struct {
	NodeID      string      `json:"node_id"`
	GeneratedAt int64       `json:"generated_at"`
	TTLSeconds  int         `json:"ttl_seconds"`
	Rules       []stunEntry `json:"rules"`
}

func RunSync() {
	if !enabled() {
		slog.Debug("stun 端口转发同步跳过", "reason", "未启用（需 shareddata Service 可用）")
		return
	}
	run()
}

func enabled() bool {
	return shareddata.Default() != nil
}

func run() {
	db := config.GetDB()
	if db == nil {
		slog.Warn("stun 端口转发同步跳过", "reason", "数据库不可用")
		return
	}

	svc := shareddata.Default()
	if svc == nil {
		slog.Warn("shareddata Service 未启动，stun 端口转发同步跳过")
		return
	}

	adoptLegacyStunRules()

	localNodeId := config.GetConfig().Shareddata.NodeID

	msgs, err := svc.ListLatestPerChannel(stunPrefix)
	if err != nil {
		slog.Error("读取 STUN bundle 失败", "err", err)
		return
	}
	slog.Debug("stun 端口转发同步开始", "topics", len(msgs))

	for _, msg := range msgs {
		var bundle stunBundle
		if err := json.Unmarshal([]byte(msg.Payload), &bundle); err != nil {
			slog.Warn("解析 STUN bundle 失败，跳过", "topic", msg.Topic, "err", err)
			continue
		}
		if len(bundle.Rules) == 0 {
			continue
		}

		// 发布者：payload 里的 node_id 优先，缺失时回退到 topic 后缀。
		publisher := bundle.NodeID
		if publisher == "" {
			publisher = strings.TrimPrefix(msg.Topic, stunPrefix)
		}
		// 自己发布的 STUN 规则只供其他节点使用；在本机再建 direct 转发会绕公网回环。
		if localNodeId != "" && publisher == localNodeId {
			for i := range bundle.Rules {
				removeSelfStunForward(bundle.Rules[i].Name)
			}
			continue
		}

		for i := range bundle.Rules {
			e := &bundle.Rules[i]
			handleEntry(e)
		}
	}
}

// removeSelfStunForward 清理本机此前为“自己发布的 STUN 规则”生成的 direct 转发。
func removeSelfStunForward(name string) {
	if name == "" {
		return
	}
	db := config.GetDB()
	if db == nil {
		return
	}
	var rule portfwd.PortForwarding
	err := db.Where("name = ? AND source = ? AND direction = ?",
		name, portfwd.SourceStun, portfwd.DirectionDirect).First(&rule).Error
	if err != nil {
		return
	}

	// legacy: stop in-process; daemon enabled: reconcile picks up deleted row
	if daemon.GlobalClient == nil {
		if running, _ := portfwd.GlobalPortForwarder.Status(rule.ID); running {
			if err := portfwd.GlobalPortForwarder.RemoveForward(rule.ID); err != nil {
				slog.Warn("stunpf: 停止本机 STUN 转发失败", "name", name, "err", err)
				return
			}
		}
	}

	if err := db.Delete(&rule).Error; err != nil {
		slog.Error("stunpf: 删除本机 STUN 转发失败", "name", name, "err", err)
		return
	}
	slog.Info("stunpf: 已移除本机发布的 STUN 规则对应的转发", "name", name)

	if daemon.GlobalClient != nil {
		daemon.DoSync()
	}
}

func handleEntry(e *stunEntry) {
	db := config.GetDB()
	if db == nil {
		return
	}

	publicPort := 0
	if e.PublicPort != "" {
		if n, err := strconv.Atoi(e.PublicPort); err == nil {
			publicPort = n
		}
	}
	if e.PublicHost == "" || publicPort == 0 {
		slog.Warn("STUN 规则缺少公网地址，跳过", "name", e.Name)
		return
	}

	targetPort := 0
	if e.TargetPort != "" {
		if n, err := strconv.Atoi(e.TargetPort); err == nil {
			targetPort = n
		}
	}
	if e.TargetHost == "" || targetPort == 0 {
		slog.Debug("STUN 规则缺少内网目标，跳过", "name", e.Name)
		return
	}

	var rule portfwd.PortForwarding
	found := false
	if err := db.Where("name = ?", e.Name).First(&rule).Error; err == nil {
		found = true
	}

	if !found {
		// 自动创建 direct 转发（监听内网 TargetPort，转发到公网 PublicHost:PublicPort）
		rule = portfwd.PortForwarding{
			Name:            e.Name,
			Direction:       portfwd.DirectionDirect,
			Port:            targetPort,
			BindAddress:     portfwd.DefaultDirectBindAddress,
			TargetHost:      e.PublicHost,
			TargetPort:      publicPort,
			SshConnectionId: 0,
			Status:          false,
			Source:          portfwd.SourceStun,
			Remark:          fmt.Sprintf("[STUN] %s → %s:%d (public)", e.Name, e.PublicHost, publicPort),
		}
		if err := db.Create(&rule).Error; err != nil {
			slog.Error("stunpf: 创建 direct 转发失败", "name", e.Name, "err", err)
			return
		}
		slog.Info("stunpf: 已创建 direct 转发规则（未启动）",
			"name", e.Name, "port", targetPort, "target", e.PublicHost+":"+strconv.Itoa(publicPort))
		return
	}

	// 已存在：维护目标地址（只更 direct 转发）
	if rule.Direction != portfwd.DirectionDirect {
		slog.Debug("STUN 规则对应非 direct 转发，跳过", "name", e.Name, "direction", rule.Direction)
		return
	}

	if strings.TrimSpace(rule.BindAddress) == "" {
		rule.BindAddress = portfwd.DefaultDirectBindAddress
	}

	needUpdate := false
	if rule.TargetHost != e.PublicHost {
		rule.TargetHost = e.PublicHost
		needUpdate = true
	}
	if rule.TargetPort != publicPort {
		rule.TargetPort = publicPort
		needUpdate = true
	}
	if rule.Port != targetPort {
		rule.Port = targetPort
		needUpdate = true
	}

	if !needUpdate {
		return
	}

	if err := db.Save(&rule).Error; err != nil {
		slog.Error("stunpf: 更新 direct 转发失败", "name", e.Name, "err", err)
		return
	}
	slog.Info("stunpf: direct 转发目标已更新",
		"name", e.Name, "target", e.PublicHost+":"+strconv.Itoa(publicPort))

	// daemon enabled: reconcile handles teardown + restart; legacy: directly mutate
	if daemon.GlobalClient != nil {
		daemon.DoSync()
		return
	}

	// legacy path: stop old → save → restart if enabled
	running, _ := portfwd.GlobalPortForwarder.Status(rule.ID)
	configuredEnabled := rule.Status
	if running {
		if err := portfwd.GlobalPortForwarder.RemoveForward(rule.ID); err != nil {
			slog.Warn("stunpf: 停止旧转发失败", "name", e.Name, "err", err)
			return
		}
	}
	if configuredEnabled {
		if err := portfwd.GlobalPortForwarder.AddForward(nil, &rule, nil, nil); err != nil {
			slog.Error("stunpf: 重启转发失败", "name", e.Name, "err", err)
			return
		}
		slog.Info("stunpf: direct 转发已重启", "name", e.Name)
	}
}

// adoptLegacyStunRules 回填历史 STUN 自动规则的来源标记。
// 早期版本没有 source 字段，这里按自动生成时固定的备注前缀识别；手动规则不会命中。
func adoptLegacyStunRules() {
	db := config.GetDB()
	if db == nil {
		return
	}
	res := db.Model(&portfwd.PortForwarding{}).
		Where("direction = ?", portfwd.DirectionDirect).
		Where("(source = ? OR source = '' OR source IS NULL)", portfwd.SourceManual).
		Where("(remark LIKE ? OR name LIKE ?)", "[STUN]%", "stun.%").
		Update("source", portfwd.SourceStun)
	if res.Error != nil {
		slog.Warn("stunpf: 回填存量规则来源失败", "err", res.Error)
		return
	}
	if res.RowsAffected > 0 {
		slog.Info("stunpf: 已回填存量 STUN 规则来源", "count", res.RowsAffected)
	}
}
