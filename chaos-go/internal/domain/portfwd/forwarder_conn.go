package portfwd

import (
	"fmt"
	"io"
	"log/slog"
	"net"
	"time"
)

func (pf *PortForwarder) localAcceptLoop(task *ForwardTask) {
	listener := task.getListener()
	if listener == nil {
		return
	}
	for {
		conn, err := listener.Accept()
		if err != nil {
			if task.stopped() {
				return
			}
			slog.Warn("接受本机连接失败", "ruleId", task.ruleId, "listen", task.listenAddr, "err", err)
			time.Sleep(dialRetryInterval)
			continue
		}
		task.track(conn)
		go pf.handleConnection(task, conn)
	}
}

// remoteListenLoop 负责远程转发的监听生命周期：
// startTask 已建立首个监听；中断或重连（reconnect 会 closeListener）后循环重新建立监听。
func (pf *PortForwarder) remoteListenLoop(task *ForwardTask) {
	for {
		if task.stopped() {
			return
		}
		listener := task.getListener()
		if listener == nil {
			client := task.getClient()
			if client == nil {
				time.Sleep(dialRetryInterval)
				continue
			}
			l, err := client.Listen("tcp", task.listenAddr)
			if err != nil {
				task.setLastErr(fmt.Sprintf("在 SSH 服务器侧监听 %s 失败: %v", task.listenAddr, err))
				if isAuthError(err) {
					task.clientMu.Lock()
					task.reconnectOff = true
					task.clientMu.Unlock()
					slog.Error("SSH 远程监听认证失败，已停止自动重试",
						"ruleId", task.ruleId, "listen", task.listenAddr, "err", err)
					return
				}
				slog.Warn("SSH 远程监听失败，稍后重试",
					"ruleId", task.ruleId, "listen", task.listenAddr, "err", err)
				pf.reconnect(task)
				time.Sleep(dialRetryInterval)
				continue
			}
			task.setListener(l)
			listener = l
			task.setLastErr("")
			slog.Info("SSH 远程监听已建立", "ruleId", task.ruleId, "listen", task.listenAddr)
		}

		pf.serveRemoteListener(task, listener)
		task.setListener(nil)
		_ = listener.Close()

		if task.stopped() {
			return
		}
		slog.Warn("SSH 远程监听中断，准备重建", "ruleId", task.ruleId, "listen", task.listenAddr)
		time.Sleep(dialRetryInterval)
	}
}

func (pf *PortForwarder) serveRemoteListener(task *ForwardTask, listener net.Listener) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		task.track(conn)
		go pf.handleConnection(task, conn)
	}
}

func (pf *PortForwarder) handleConnection(task *ForwardTask, listenConn net.Conn) {
	defer func() {
		task.untrack(listenConn)
		listenConn.Close()
	}()

	otherConn, err := task.dialOtherSide()
	if err != nil {
		task.setLastErr(err.Error())
		slog.Warn("建立对端连接失败",
			"ruleId", task.ruleId, "direction", task.direction, "target", task.targetAddr, "err", err)
		return
	}
	defer otherConn.Close()

	task.setLastErr("")
	slog.Info("开始转发",
		"ruleId", task.ruleId, "direction", task.direction,
		"listen", task.listenAddr, "target", task.targetAddr)

	done := make(chan struct{}, 2)
	go func() {
		if _, err := io.Copy(otherConn, listenConn); err != nil && err != io.EOF {
			slog.Warn("转发中断（接入→对端）", "ruleId", task.ruleId, "err", err)
		}
		done <- struct{}{}
	}()
	go func() {
		if _, err := io.Copy(listenConn, otherConn); err != nil && err != io.EOF {
			slog.Warn("转发中断（对端→接入）", "ruleId", task.ruleId, "err", err)
		}
		done <- struct{}{}
	}()
	<-done
}

func (task *ForwardTask) dialOtherSide() (net.Conn, error) {
	if task.direction == DirectionLocal {
		return task.dialTargetViaSSH()
	}
	return task.dialDirectTarget()
}

func (task *ForwardTask) dialDirectTarget() (net.Conn, error) {
	deadline := time.Now().Add(connectRetry)
	lastErr := error(errTunnelClosed)
	for {
		if task.stopped() {
			return nil, errTunnelClosed
		}
		conn, err := net.DialTimeout("tcp", task.targetAddr, localDialTimeout)
		if err == nil {
			return conn, nil
		}
		lastErr = err
		if time.Now().After(deadline) {
			return nil, lastErr
		}
		select {
		case <-time.After(dialRetryInterval):
		case <-task.ctx.Done():
			return nil, errTunnelClosed
		}
	}
}

func (task *ForwardTask) dialTargetViaSSH() (net.Conn, error) {
	deadline := time.Now().Add(connectRetry)
	lastErr := error(errTunnelClosed)
	for {
		if task.stopped() {
			return nil, errTunnelClosed
		}

		if client := task.getClient(); client != nil {
			conn, err := client.Dial("tcp", task.targetAddr)
			if err == nil {
				return conn, nil
			}
			lastErr = err

			task.owner.reconnect(task)
		}

		if time.Now().After(deadline) {
			return nil, lastErr
		}
		select {
		case <-time.After(dialRetryInterval):
		case <-task.ctx.Done():
			return nil, errTunnelClosed
		}
	}
}
