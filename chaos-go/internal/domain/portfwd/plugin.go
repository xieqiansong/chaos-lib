package portfwd

import (
	"context"
	"log/slog"
	"time"

	"chaos-go/internal/framework/config"
	"chaos-go/internal/framework/plugin"
	"chaos-go/internal/framework/scheduler"
	"chaos-go/internal/framework/web"
)

func init() {
	plugin.Register(plugin.Registration{
		Meta: plugin.Meta{
			ID:           "portfwd",
			Name:         "端口转发",
			Version:      "1.0.0",
			Dependencies: nil,
		},
		Models: []any{&PortForwarding{}, &SshConnection{}},
		RegisterRoutes: func(rg *web.RouterGroup) {
			RegisterV1(rg)
		},
		Start: func() error {
			cfg := config.GetConfig()
			if cfg.Portfwd.DaemonAddr != "" {
				// daemon 集成启用 → 停掉单体内置 GlobalPortForwarder，
				// 释放所有 listener 避免与 daemon 进程端口冲突。
				slog.Info("portfwd plugin: daemon 集成已启用，停止单体内置 GlobalPortForwarder")
				GlobalPortForwarder.StopAll()
			}
			return nil
		},
		Stop: func() error {
			GlobalPortForwarder.StopAll()
			return nil
		},
		Tasks: []scheduler.TaskSpec{
			{
				Name:       "端口转发自愈",
				Cron:       "0/15 * * * * *",
				Timeout:    60 * time.Second,
				SkipIfBusy: true,
				Run:        runSelfHeal,
			},
		},
	})
}

// runSelfHeal routes to the right runtime based on daemon configuration.
// daemon enabled → delegate to daemon's periodic Sync (this cron skips);
// legacy → run the original SelfHealForwards DB-scan + GlobalPortForwarder path.
func runSelfHeal(ctx context.Context) error {
	if config.GetConfig().Portfwd.DaemonAddr != "" {
		slog.Debug("端口转发自愈: daemon 已启用，跳过（daemon plugin 定时 reconcile 兜底）")
		return nil
	}
	SelfHealForwards(ctx)
	return nil
}
