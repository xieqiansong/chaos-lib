package daemon

import (
	"context"
	"log/slog"
	"sync"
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

// SyncAndCheck fires a reconcile and returns the daemon's final observed status
// for ruleID (running, lastErr, reconnects, startedAt).
// Used by SetForwardStatus to surface daemon-side failures (SSH dial etc.)
// without the caller needing BuildSyncRequest.
func SyncAndCheck(ctx context.Context, ruleID int) (bool, string, int, int64) {
	if GlobalClient == nil {
		return false, "", 0, 0
	}
	req, err := BuildSyncRequest()
	if err != nil {
		slog.Warn("SyncAndCheck: BuildSyncRequest failed", "err", err)
		return false, "", 0, 0
	}
	resp, err := GlobalClient.Sync(ctx, req)
	if err != nil {
		slog.Warn("SyncAndCheck: daemon sync failed", "err", err)
		return false, "", 0, 0
	}
	for _, s := range resp.Skipped {
		if s.RuleID == ruleID {
			return false, s.Reason, 0, 0
		}
	}
	status, err := GlobalClient.Status(ctx)
	if err != nil {
		return false, "", 0, 0
	}
	for _, s := range status.Rules {
		if s.RuleID == ruleID {
			return s.Running, s.LastError, s.SSHReconnectCount, s.StartedAt
		}
	}
	return false, "", 0, 0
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
	// Build rule_id → last_error map for rules daemon knows about.
	// Rules absent from daemon snapshot should have last_error cleared.
	rules := make(map[int]string, len(resp.Rules))
	for _, s := range resp.Rules {
		rules[s.RuleID] = s.LastError
	}
	// Always write the observed last_error (including empty = cleared).
	// Raw SQL — avoid importing portfwd package (prevents import cycle).
	for ruleID, lastErr := range rules {
		res := db.Table("port_forwarding").
			Where("id = ?", ruleID).
			Update("last_error", lastErr)
		if res.Error != nil {
			slog.Warn("daemon plugin: status writeback failed",
				"ruleId", ruleID, "err", res.Error)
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
		Stop:  stop,
	})
}

var (
	runMu     sync.Mutex
	runCancel context.CancelFunc
	runWG     sync.WaitGroup
)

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

	ctx, cancel := context.WithCancel(context.Background())
	runMu.Lock()
	runCancel = cancel
	runMu.Unlock()
	runWG.Add(2)
	go func() { defer runWG.Done(); periodicSync(ctx) }()
	go func() { defer runWG.Done(); periodicStatus(ctx) }()

	slog.Info("daemon plugin started", "addr", cfg.Portfwd.DaemonAddr)
	return nil
}

// stop 取消周期轮询并等待 goroutine 退出。
func stop() error {
	runMu.Lock()
	cancel := runCancel
	runCancel = nil
	runMu.Unlock()
	if cancel != nil {
		cancel()
		runWG.Wait()
	}
	return nil
}

func periodicSync(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			if GlobalClient.Healthz(probeCtx) == nil {
				doSync(ctx)
			}
			cancel()
		}
	}
}

func periodicStatus(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			if GlobalClient.Healthz(probeCtx) == nil {
				doStatus(ctx)
			}
			cancel()
		}
	}
}
