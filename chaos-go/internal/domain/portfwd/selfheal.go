package portfwd

import (
	"context"
	"log/slog"

	"golang.org/x/crypto/ssh"
)

// SelfHealForwards 被 scheduler cron 周期性调用，检测并拉起掉掉的转发规则。
// 同一 SSH 连接只 dial 一次，缩短单轮自愈的总耗时。
//
// 自愈分两阶段：
//  1. EvictReconnectOffs：清理 SSH 认证失败后陷入 reconnectOff=true 的僵尸任务
//  2. 主循环：检测 DB 里 Status=true 但 GlobalPortForwarder 里不存在的 rule → 重新 AddForward
func SelfHealForwards(ctx context.Context) {
	// 阶段 1：先清僵尸，让它们从 forwards map 移除，Status() 随后返回 false
	if zombies := GlobalPortForwarder.EvictReconnectOffs(); len(zombies) > 0 {
		slog.Info("自愈：已清理僵尸转发", "count", len(zombies))
	}

	rules, err := FindEnabledPortForwardings(ctx)
	if err != nil {
		slog.Warn("端口转发自愈扫描失败", "err", err)
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}

	sshClientCache := make(map[int]*ssh.Client)
	failedConns := make(map[int]bool)

	for i := range rules {
		rule := &rules[i]
		if running, _ := GlobalPortForwarder.Status(rule.ID); running {
			continue
		}
		_ = rule.normalize()
		var conn *SshConnection
		var preClient *ssh.Client
		if rule.Direction != DirectionDirect {
			loaded, lerr := FindSshConnByID(ctx, rule.SshConnectionId)
			if lerr != nil {
				continue
			}
			conn = loaded

			if cached, ok := sshClientCache[loaded.ID]; ok {
				preClient = cached
			} else if failedConns[loaded.ID] {
				slog.Debug("自愈跳过：同一 SSH 连接已确认不可用",
					"ruleId", rule.ID, "name", rule.Name, "sshConnId", loaded.ID)
				continue
			} else {
				// 单条 SSH 探测也用 ctx 控制，scheduler 超时能真正打断
				client, derr := loaded.dialContext(ctx)
				if derr != nil {
					failedConns[loaded.ID] = true
					slog.Debug("自愈跳过：SSH 连接不可用",
						"ruleId", rule.ID, "name", rule.Name,
						"sshAddr", loaded.sshAddr(), "err", derr)
					continue
				}
				sshClientCache[loaded.ID] = client
				preClient = client
			}
		}
		if err := GlobalPortForwarder.AddForward(ctx, rule, conn, preClient); err != nil {
			slog.Debug("端口转发自愈重连失败",
				"ruleId", rule.ID, "name", rule.Name, "err", err)
		} else {
			slog.Info("端口转发自愈重连成功", "ruleId", rule.ID, "name", rule.Name)
		}
	}
}
