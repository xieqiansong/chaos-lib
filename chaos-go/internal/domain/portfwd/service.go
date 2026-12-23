package portfwd

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"chaos-go/internal/platform/daemon"
)

var (
	ErrAlreadyRunning = errors.New("portfwd: 该端口转发已启动")
	ErrNotRunning     = errors.New("portfwd: 该端口转发未启动")
	ErrConnRequired   = errors.New("portfwd: SSH 连接不存在，无法启动")
	ErrInvalidRule    = errors.New("portfwd: 转发规则不合法")
)

// useDaemon reports whether chaos-daemon is enabled and reachable.
// When true, chaos-go delegates runtime decisions to the daemon and only
// touches the DB; when false, the legacy GlobalPortForwarder path is used.
func useDaemon() bool {
	return daemon.GlobalClient != nil
}

// runningStatus returns (running, lastError, reconnects, startedAt) for a rule.
// Routes to daemon or GlobalPortForwarder based on configuration.
func runningStatus(ruleID int) (bool, string, int, int64) {
	if useDaemon() {
		resp, err := daemon.GlobalClient.Status(context.Background())
		if err != nil {
			return false, "", 0, 0
		}
		for _, s := range resp.Rules {
			if s.RuleID == ruleID {
				return s.Running, s.LastError, s.SSHReconnectCount, s.StartedAt
			}
		}
		return false, "", 0, 0
	}
	running, lastErr := GlobalPortForwarder.Status(ruleID)
	return running, lastErr, 0, 0
}

func ValidateSshConnForCreate(conn *SshConnection) error {
	return conn.validateForSave(true)
}

func ValidateSshConnForUpdate(conn *SshConnection) error {
	return conn.validateForSave(false)
}

func GuardSshConnDeletion(conn *SshConnection) error {
	count, err := CountPortForwardingsByConn(context.Background(), conn.ID)
	if err != nil {
		return fmt.Errorf("校验关联转发失败: %v", err)
	}
	if count > 0 {
		return fmt.Errorf("该 SSH 连接被 %d 条转发规则引用，请先删除相关规则", count)
	}
	return nil
}

func TestSshConn(ctx context.Context, id int) (*SshTestResult, error) {
	conn, err := FindSshConnByID(ctx, id)
	if err != nil {
		return nil, err
	}
	client, err := conn.dial()
	if err != nil {
		slog.Warn("SSH 连接测试失败", "sshAddr", conn.sshAddr(), "username", conn.Username, "err", err)
		return nil, fmt.Errorf("连接失败: %w", err)
	}
	defer client.Close()
	return &SshTestResult{
		SshAddr:       conn.sshAddr(),
		ServerVersion: string(client.ServerVersion()),
		RemoteAddr:    client.RemoteAddr().String(),
	}, nil
}

func ValidatePortForward(pf *PortForwarding) error {
	if err := pf.normalize(); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidRule, err)
	}
	if err := pf.validateFields(); err != nil {
		return err
	}

	if pf.Direction != DirectionDirect {
		if pf.SshConnectionId <= 0 {
			return fmt.Errorf("请选择 SSH 连接")
		}
		exists, err := SshConnExists(context.Background(), pf.SshConnectionId)
		if err != nil {
			return fmt.Errorf("校验 SSH 连接失败: %v", err)
		}
		if !exists {
			return fmt.Errorf("SSH 连接不存在")
		}
	}
	if strings.TrimSpace(pf.Name) == "" {
		switch pf.Direction {
		case DirectionRemote:
			pf.Name = fmt.Sprintf("[R] %s → %s", pf.listenAddr(), pf.targetAddr())
		case DirectionDirect:
			pf.Name = fmt.Sprintf("[D] %s → %s", pf.listenAddr(), pf.targetAddr())
		default:
			pf.Name = fmt.Sprintf("[L] %s → %s", pf.listenAddr(), pf.targetAddr())
		}
	}
	return nil
}

func PreparePortForwardForCreate(pf *PortForwarding) error {
	pf.Status = false
	pf.Source = SourceManual
	return ValidatePortForward(pf)
}

// GuardPortForwardUpdate blocks edits to a running rule when using the legacy
// single-process GlobalPortForwarder. When daemon is enabled this check is
// skipped because runtime ownership has moved to daemon.
func GuardPortForwardUpdate(pf *PortForwarding) error {
	if useDaemon() {
		return ValidatePortForward(pf)
	}
	if running, _ := GlobalPortForwarder.Status(pf.ID); running {
		return fmt.Errorf("该转发正在运行，请先停止后再修改")
	}
	return ValidatePortForward(pf)
}

// StopPortForwardOnDelete tears down a rule after it has been (soft-)deleted from DB.
//
// 注意：crud delete 现在会先 Commit 再调 AfterDelete，这里已经不在事务内了。
// daemon 模式：DB 已删 → DoSync 感知不到这条 rule → daemon 自动从 runtime 移除转发
// legacy 模式：直接停进程内转发
func StopPortForwardOnDelete(pf *PortForwarding) error {
	if useDaemon() {
		// 软删已落库，daemon 下次全量同步时这条 rule 就会消失；立即触发一次 DoSync 加速生效
		daemon.DoSync()
		return nil
	}
	if running, _ := GlobalPortForwarder.Status(pf.ID); running {
		if err := GlobalPortForwarder.RemoveForward(pf.ID); err != nil {
			return fmt.Errorf("停止端口转发失败: %v", err)
		}
	}
	return nil
}

// SetForwardStatus toggles one rule's enabled state.
//
// daemon mode: write DB + trigger reconcile + check result.
// legacy mode: directly AddForward / RemoveForward on GlobalPortForwarder.
func SetForwardStatus(ctx context.Context, id int, enable bool) (*PortForwardingResponse, error) {
	rule, err := FindPortForwardingByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := rule.normalize(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidRule, err)
	}

	if useDaemon() {
		if enable && rule.Direction != DirectionDirect {
			if _, err := FindSshConnByID(ctx, rule.SshConnectionId); err != nil {
				return nil, ErrConnRequired
			}
		}
		rule.Status = enable
		if err := SavePortForwarding(ctx, rule); err != nil {
			return nil, fmt.Errorf("更新状态失败: %w", err)
		}
		running, reason, reconnects, startedAt := daemon.SyncAndCheck(context.Background(), rule.ID)
		if enable && !running {
			// daemon 没有把规则跑起来：reason != "" 是明确拒绝（端口占用 / SSH 失败等），
			// reason == "" 说明 sync 或 status 请求本身失败（daemon 卡死 / 不可达）。
			rule.Status = false
			SavePortForwarding(ctx, rule)
			out := toPortForwardingResponse(rule, false, reason, 0, 0)
			if reason == "" {
				return &out, fmt.Errorf("daemon 未响应，端口转发未启动（请检查 chaos-daemon 是否正常）")
			}
			return &out, fmt.Errorf("daemon 启动失败: %s", reason)
		}
		out := toPortForwardingResponse(rule, running, reason, reconnects, startedAt)
		return &out, nil
	}

	// --- legacy path ---
	running, _ := GlobalPortForwarder.Status(rule.ID)
	if enable {
		if running {
			return nil, ErrAlreadyRunning
		}

		var conn *SshConnection
		if rule.Direction != DirectionDirect {
			loaded, err := FindSshConnByID(ctx, rule.SshConnectionId)
			if err != nil {
				return nil, ErrConnRequired
			}
			conn = loaded
		}
		if err := GlobalPortForwarder.AddForward(nil, rule, conn, nil); err != nil {
			return nil, fmt.Errorf("启动端口转发失败: %w", err)
		}
		rule.Status = true
	} else {
		if !running {
			return nil, ErrNotRunning
		}
		if err := GlobalPortForwarder.RemoveForward(rule.ID); err != nil {
			return nil, fmt.Errorf("停止端口转发失败: %w", err)
		}
		rule.Status = false
	}
	if err := SavePortForwarding(ctx, rule); err != nil {
		return nil, fmt.Errorf("更新状态失败: %w", err)
	}
	running, lastErr := GlobalPortForwarder.Status(rule.ID)
	resp := toPortForwardingResponse(rule, running, lastErr, 0, 0)
	return &resp, nil
}

// PortForwardingsToResponse converts DB rows → API response.
// daemon mode: queries daemon for runtime state.
func PortForwardingsToResponse(rows []*PortForwarding) any {
	out := make([]PortForwardingResponse, 0, len(rows))

	var daemonStatuses map[int]daemon.RuleStatus
	var daemonStatusErr error
	if useDaemon() {
		resp, err := daemon.GlobalClient.Status(context.Background())
		if err == nil {
			daemonStatuses = make(map[int]daemon.RuleStatus, len(resp.Rules))
			for _, s := range resp.Rules {
				daemonStatuses[s.RuleID] = s
			}
		} else {
			daemonStatusErr = err
		}
	}

	for _, r := range rows {
		_ = r.normalize()

		var running bool
		var lastErr string
		var reconnects int
		var startedAt int64
		if daemonStatuses != nil {
			if s, ok := daemonStatuses[r.ID]; ok {
				running = s.Running
				lastErr = s.LastError
				reconnects = s.SSHReconnectCount
				startedAt = s.StartedAt
			}
			// daemonStatuses 里没有这条 rule → daemon 认为它没在跑
			// （可能 daemon 刚启动还没 sync 到，或者 rule status=false 被过滤掉了）
			// 这种情况 running=false，其他都是零值
		} else if daemonStatusErr != nil {
			// daemon 不可达时必须显式回写错误，不能静默回退到 legacy。
			// 否则 UI 只会看到 Running=false + 空错误，完全无法定位问题。
			lastErr = fmt.Sprintf("daemon 状态获取失败: %v", daemonStatusErr)
		} else {
			running, lastErr = GlobalPortForwarder.Status(r.ID)
		}
		out = append(out, toPortForwardingResponse(r, running, lastErr, reconnects, startedAt))
	}
	return out
}

// PruneAutoForwards cleans up auto-generated forwarding rules whose source
// is no longer in the authoritative registry snapshot.
func PruneAutoForwards(ctx context.Context, source string, keepNames []string) (int, error) {
	if !strings.HasPrefix(source, SourceServiceRegistryPrefix) {
		return 0, nil
	}
	rules, err := FindPortForwardingsBySource(ctx, source)
	if err != nil {
		return 0, err
	}
	keep := make(map[string]struct{}, len(keepNames))
	for _, name := range keepNames {
		keep[name] = struct{}{}
	}

	removed := 0
	for i := range rules {
		if _, ok := keep[rules[i].Name]; ok {
			continue
		}
		if useDaemon() {
			rules[i].Status = false
			if err := SavePortForwarding(ctx, &rules[i]); err != nil {
				slog.Error("portfwd: 标记自动转发禁用失败",
					"ruleId", rules[i].ID, "name", rules[i].Name, "err", err)
				continue
			}
			if err := DeletePortForwarding(ctx, &rules[i]); err != nil {
				slog.Error("portfwd: 删除自动转发失败",
					"ruleId", rules[i].ID, "name", rules[i].Name, "err", err)
				continue
			}
			removed++
			continue
		}
		// legacy
		if running, _ := GlobalPortForwarder.Status(rules[i].ID); running {
			if err := GlobalPortForwarder.RemoveForward(rules[i].ID); err != nil {
				slog.Warn("portfwd: 停止待清理的自动转发失败",
					"ruleId", rules[i].ID, "name", rules[i].Name, "err", err)
				continue
			}
		}
		if err := DeletePortForwarding(ctx, &rules[i]); err != nil {
			slog.Error("portfwd: 删除自动转发失败",
				"ruleId", rules[i].ID, "name", rules[i].Name, "err", err)
			continue
		}
		removed++
	}

	if removed > 0 && useDaemon() {
		daemon.DoSync()
	}
	return removed, nil
}
