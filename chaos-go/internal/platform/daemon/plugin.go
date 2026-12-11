package daemon

import (
	"context"
	"log/slog"
	"time"

	"chaos-go/internal/framework/config"
	"chaos-go/internal/framework/plugin"
)

// GlobalClient is set in Start() when daemon_addr is configured.
// All callers check for nil before invoking — nil means "daemon disabled".
var GlobalClient *DaemonClient

// DoSync triggers one BuildSyncRequest + daemon.Sync cycle.
// Safe to call from any goroutine. No-op if daemon is disabled or unreachable.
func DoSync() {
	if GlobalClient == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	doSync(ctx)
}

// DoStatus triggers one daemon.Status + DB last_error writeback cycle.
func DoStatus() {
	if GlobalClient == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	doStatus(ctx)
}

// SyncAndCheck fires a reconcile and returns whether ruleID ended up running.
// Used by SetForwardStatus to surface daemon-side failures (SSH dial etc.)
// without the caller needing BuildSyncRequest.
func SyncAndCheck(ctx context.Context, ruleID int) (running bool, lastErr string) {
	if GlobalClient == nil {
		return false, ""
	}
	req, err := BuildSyncRequest()
	if err != nil {
		slog.Warn("SyncAndCheck: BuildSyncRequest failed", "err", err)
		return false, ""
	}
	resp, err := GlobalClient.Sync(ctx, req)
	if err != nil {
		slog.Warn("SyncAndCheck: daemon sync failed", "err", err)
		return false, ""
	}
	for _, s := range resp.Skipped {
		if s.RuleID == ruleID {
			return false, s.Reason
		}
	}
	status, err := GlobalClient.Status(ctx)
	if err != nil {
		return false, ""
	}
	for _, s := range status.Rules {
		if s.RuleID == ruleID {
			return s.Running, s.LastError
		}
	}
	return false, ""
}

func doSync(ctx context.Context) {
	req, err := BuildSyncRequest()
	if err != nil {
		slog.Warn("daemon plugin: BuildSyncRequest failed", "err", err)
		return
	}
	resp, err := GlobalClient.Sync(ctx, req)
	if err != nil {
		slog.Debug("daemon plugin: sync failed", "err", err)
		return
	}
	if len(resp.Skipped) > 0 {
		for _, s := range resp.Skipped {
			slog.Warn("daemon sync skipped rule", "ruleId", s.RuleID, "reason", s.Reason)
		}
	} else if resp.Added+resp.Updated+resp.Removed > 0 {
		slog.Info("daemon sync done",
			"added", resp.Added, "updated", resp.Updated, "removed", resp.Removed)
	}
}

func doStatus(ctx context.Context) {
	resp, err := GlobalClient.Status(ctx)
	if err != nil {
		slog.Debug("daemon plugin: status fetch failed", "err", err)
		return
	}
	db := config.GetDB()
	if db == nil {
		return
	}
	for _, s := range resp.Rules {
		if s.LastError == "" {
			continue
		}
		// Raw SQL — avoid importing portfwd package (prevents import cycle).
		res := db.Table("port_forwarding").
			Where("id = ?", s.RuleID).
			Update("last_error", s.LastError)
		if res.Error != nil {
			slog.Warn("daemon plugin: status writeback failed",
				"ruleId", s.RuleID, "err", res.Error)
		}
	}
}

func init() {
	plugin.Register(plugin.Registration{
		Meta: plugin.Meta{
			ID:           "daemon",
			Name:         "端口转发 daemon 客户端",
			Version:      "1.0.0",
			Dependencies: nil,
		},
		Start: start,
	})
}

// appCtx legacy placeholder removed — goroutines run until process exit now.

func start() error {
	cfg := config.GetConfig()
	if cfg.Portfwd.DaemonAddr == "" {
		slog.Info("daemon plugin: daemon_addr 未配置，daemon 集成禁用（fallback 到 GlobalPortForwarder）")
		return nil
	}

	GlobalClient = NewDaemonClient(cfg.Portfwd.DaemonAddr)

	probeCtx, probeCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer probeCancel()
	if err := GlobalClient.Healthz(probeCtx); err == nil {
		doSync(context.Background())
	} else {
		slog.Warn("daemon plugin: daemon 未就绪，定时轮询启动后自动重试", "err", err)
	}

	// goroutines run until process exit; chaos-go shutdown cancels everything
	go periodicSync()
	go periodicStatus()

	slog.Info("daemon plugin started", "addr", cfg.Portfwd.DaemonAddr)
	return nil
}

func periodicSync() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		probeCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		if GlobalClient.Healthz(probeCtx) == nil {
			doSync(context.Background())
		}
		cancel()
	}
}

func periodicStatus() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		probeCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		if GlobalClient.Healthz(probeCtx) == nil {
			doStatus(context.Background())
		}
		cancel()
	}
}
