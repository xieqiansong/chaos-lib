package shareddata

import (
	"fmt"
	"log/slog"
	"sync"
	"time"

	"chaos-go/internal/framework/config"
	"chaos-go/internal/framework/plugin"
	"chaos-go/internal/framework/web"
	supabasepkg "chaos-go/internal/platform/supabase"
)

// Service 全局单例，便于未来 handler 层通过 shareddata.Default() 获取。
// 采用显式构造 + 懒加载模式，避免 init() 里做重活。
var (
	defaultSvc *Service
	svcOnce    sync.Once
)

// Default 返回全局 Service 实例。在 plugin.Start() 之后才可用。
// 启动前调用返回 nil（调用方应先判空）。
func Default() *Service {
	return defaultSvc
}

// StartAll 初始化全局 Service，注册所有 enabled 的 provider，然后启动。
// 内部只注册 provider 的条件：对应 config 已 enabled。
// 如果 shareddata.node_id 未配置，直接不注册任何 provider，避免各 provider 各自报错。
func StartAll() error {
	svcOnce.Do(func() {
		cfg := config.GetConfig()
		if cfg.Shareddata.NodeID == "" {
			slog.Error("shareddata: shareddata.node_id 未配置，所有 provider 已跳过启动")
			return
		}

		repo := NewRepository()
		defaultSvc = NewService(repo)

		if cfg.Mqtt.Enabled {
			defaultSvc.Register(NewMqttProvider(cfg.Mqtt))
			for i, extra := range cfg.Mqtt.Additional {
				if extra.Broker == "" {
					slog.Warn("shareddata: mqtt.additional 条目缺少 broker，已跳过", "index", i)
					continue
				}
				name := extra.Name
				if name == "" {
					name = fmt.Sprintf("mqtt-%d", i+2)
				}
				sub := cfg.Mqtt
				sub.Broker = extra.Broker
				sub.ClientID = extra.ClientID
				sub.Username = extra.Username
				sub.Password = extra.Password
				if extra.Prefix != "" {
					sub.Prefix = extra.Prefix
				}
				defaultSvc.Register(NewNamedMqttProvider(name, sub))
			}
		} else {
			slog.Info("shareddata: MQTT provider 已禁用")
		}
		// Supabase：自动检测 supabase config，配好就启用
		if supabasepkg.Get() != nil {
			sbP := NewSupabaseProvider("shareddata_messages", 10*time.Second)
			defaultSvc.Register(sbP)
			slog.Info("shareddata: Supabase provider 已注册（10s 轮询）")
		}

		// 未来扩展点：
		// if cfg.WebDAV.Enabled { defaultSvc.Register(NewWebDAVProvider(cfg.WebDAV)) }
		// if cfg.GitHub.Enabled { defaultSvc.Register(NewGitHubProvider(cfg.GitHub)) }

		if len(defaultSvc.registry) == 0 {
			slog.Warn("shareddata: 没有任何启用的 provider，Service 不会发送/接收消息")
		}
		defaultSvc.Start()
	})
	return nil
}

// StopAll 优雅关闭全局 Service。可重复调用。
func StopAll() {
	if defaultSvc != nil {
		defaultSvc.Stop()
	}
}

func init() {
	plugin.Register(plugin.Registration{
		Meta: plugin.Meta{
			ID:      "shareddata",
			Name:    "数据共享中心",
			Version: "0.1.0",
		},
		Models: []any{&SharedMessage{}},
		RegisterRoutes: func(rg *web.RouterGroup) {
			RegisterV1(rg)
		},
		Start: func() error { return StartAll() },
		Stop:  func() error { StopAll(); return nil },
	})
}
