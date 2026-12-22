package portfwd

import (
	"log/slog"
	"strings"
	"time"
)

func (pf *PortForwarder) keepAliveLoop(task *ForwardTask) {
	ticker := time.NewTicker(keepAlivePeriod)
	defer ticker.Stop()
	for {
		select {
		case <-task.ctx.Done():
			return
		case <-ticker.C:
		}

		task.clientMu.Lock()
		client := task.client
		stopped := task.reconnectOff
		task.clientMu.Unlock()
		if stopped {
			return
		}
		if client == nil {
			continue
		}
		if _, _, err := client.SendRequest("keepalive@openssh.com", true, nil); err != nil {
			slog.Warn("SSH 隧道保活失败，尝试重连", "ruleId", task.ruleId, "err", err)
			pf.reconnect(task)
		}
	}
}

func (pf *PortForwarder) reconnect(task *ForwardTask) {
	task.clientMu.Lock()
	if task.reconnectOff || task.client == nil {
		task.clientMu.Unlock()
		return
	}
	task.clientMu.Unlock()

	client, err := task.sshConn.dial()
	if err != nil {
		task.setLastErr(err.Error())
		if isAuthError(err) {
			task.clientMu.Lock()
			task.reconnectOff = true
			task.clientMu.Unlock()
			slog.Error("SSH 重新认证失败，已停止自动重连",
				"ruleId", task.ruleId, "sshAddr", task.sshConn.sshAddr(), "err", err)
			return
		}
		slog.Warn("SSH 隧道重连失败，稍后重试", "ruleId", task.ruleId, "err", err)
		return
	}

	task.clientMu.Lock()
	old := task.client
	task.client = client
	task.reconnectOff = false
	task.clientMu.Unlock()

	if task.direction == DirectionRemote {
		task.closeListener()
	}
	if old != nil {
		_ = old.Close()
	}
	task.setLastErr("")
	slog.Info("SSH 隧道已重连", "ruleId", task.ruleId, "direction", task.direction)
}

func isAuthError(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "unable to authenticate") ||
		strings.Contains(msg, "no supported methods remain") ||
		strings.Contains(msg, "解析私钥失败") ||
		strings.Contains(msg, "未配置密码") ||
		strings.Contains(msg, "未配置私钥")
}
