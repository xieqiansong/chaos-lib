package portfwd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	connectRetry = 15 * time.Second

	keepAlivePeriod = 30 * time.Second

	dialRetryInterval = time.Second

	localDialTimeout = 5 * time.Second
)

var errTunnelClosed = errors.New("隧道已停止")

type PortForwarder struct {
	forwards map[int]*ForwardTask
	mu       sync.RWMutex
	ctx      context.Context
	cancel   context.CancelFunc
}

type ForwardTask struct {
	ruleId     int
	direction  string
	port       int
	bindAddr   string
	listenAddr string
	targetAddr string
	sshConn    *SshConnection
	owner      *PortForwarder

	ctx    context.Context
	cancel context.CancelFunc

	listenerMu sync.Mutex
	listener   net.Listener

	clientMu     sync.Mutex
	client       *ssh.Client
	lastErr      string
	reconnectOff bool

	connsMu     sync.Mutex
	connections map[net.Conn]struct{}
}

type ForwardStatus struct {
	RuleId    int
	Direction string
	Port      int
	Listen    string
	Target    string
	SshAddr   string
	LastError string
}

func NewPortForwarder() *PortForwarder {
	ctx, cancel := context.WithCancel(context.Background())
	return &PortForwarder{forwards: make(map[int]*ForwardTask), ctx: ctx, cancel: cancel}
}

// AddForward 启动一条端口转发规则。
// ctx 用于控制 SSH 连接阶段的超时与取消；ctx 为 nil 时使用 context.Background()。
// preClient 可选，若调用方已持有与 sshConn 对应的活跃 SSH client，传入可避免重复 dial；
// 为 nil 时内部会调用 sshConn.dialContext(ctx) 新建连接。
func (pf *PortForwarder) AddForward(ctx context.Context, rule *PortForwarding, sshConn *SshConnection, preClient *ssh.Client) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := rule.normalize(); err != nil {
		return err
	}

	pf.mu.RLock()
	_, exists := pf.forwards[rule.ID]
	pf.mu.RUnlock()
	if exists {
		return fmt.Errorf("该端口转发已启动")
	}

	if isLocalSideListen(rule.Direction) {
		pf.mu.RLock()
		for _, other := range pf.forwards {
			if isLocalSideListen(other.direction) && other.listenAddr == rule.listenAddr() {
				pf.mu.RUnlock()
				return fmt.Errorf("本机端口 %d 已在其他转发中使用", rule.Port)
			}
		}
		pf.mu.RUnlock()
	}

	var client *ssh.Client
	if rule.Direction != DirectionDirect {
		if sshConn == nil {
			return fmt.Errorf("请选择 SSH 连接")
		}
		if preClient != nil {
			client = preClient
		} else {
			var err error
			client, err = sshConn.dialContext(ctx)
			if err != nil {
				return fmt.Errorf("SSH 连接失败: %v", err)
			}
		}
	}

	taskCtx, taskCancel := context.WithCancel(pf.ctx)
	task := &ForwardTask{
		ruleId: rule.ID, direction: rule.Direction, port: rule.Port,
		bindAddr: rule.BindAddress, listenAddr: rule.listenAddr(), targetAddr: rule.targetAddr(),
		sshConn: sshConn, owner: pf,
		ctx: taskCtx, cancel: taskCancel,
		client:      client,
		connections: make(map[net.Conn]struct{}),
	}

	if rule.Direction == DirectionRemote {
		listener, err := client.Listen("tcp", task.listenAddr)
		if err != nil {
			taskCancel()
			if client != nil && preClient == nil {
				client.Close()
			}
			return fmt.Errorf("在 SSH 服务器侧监听 %s 失败: %v", task.listenAddr, err)
		}
		task.setListener(listener)
	} else {

		listener, err := net.Listen("tcp", task.listenAddr)
		if err != nil {
			taskCancel()
			if client != nil && preClient == nil {
				client.Close()
			}
			return fmt.Errorf("监听本机端口 %d 失败: %v", rule.Port, err)
		}
		task.setListener(listener)
	}

	pf.mu.Lock()
	if _, dup := pf.forwards[rule.ID]; dup {
		pf.mu.Unlock()
		taskCancel()
		task.closeListener()
		if client != nil && preClient == nil {
			client.Close()
		}
		return fmt.Errorf("该端口转发已启动")
	}
	pf.forwards[rule.ID] = task
	pf.mu.Unlock()

	if rule.Direction == DirectionRemote {
		go pf.remoteListenLoop(task)
	} else {
		go pf.localAcceptLoop(task)
	}

	if rule.Direction != DirectionDirect {
		go pf.keepAliveLoop(task)
	}

	sshAddr := ""
	if sshConn != nil {
		sshAddr = sshConn.sshAddr()
	}
	slog.Info("端口转发已启动",
		"ruleId", rule.ID, "direction", rule.Direction, "listen", task.listenAddr,
		"sshAddr", sshAddr, "target", task.targetAddr)
	return nil
}

func (pf *PortForwarder) RemoveForward(ruleId int) error {
	pf.mu.Lock()
	task, exists := pf.forwards[ruleId]
	if exists {
		delete(pf.forwards, ruleId)
	}
	pf.mu.Unlock()
	if !exists {
		return nil
	}

	task.cancel()
	task.closeListener()
	task.closeClient()

	task.connsMu.Lock()
	for conn := range task.connections {
		conn.Close()
	}
	task.connsMu.Unlock()

	slog.Info("端口转发已停止", "ruleId", ruleId, "direction", task.direction, "listen", task.listenAddr)
	return nil
}

func (pf *PortForwarder) Status(ruleId int) (bool, string) {
	pf.mu.RLock()
	task, exists := pf.forwards[ruleId]
	pf.mu.RUnlock()
	if !exists {
		return false, ""
	}
	task.clientMu.Lock()
	defer task.clientMu.Unlock()
	return true, task.lastErr
}

func (pf *PortForwarder) ListForwards() []ForwardStatus {
	pf.mu.RLock()
	tasks := make([]*ForwardTask, 0, len(pf.forwards))
	for _, task := range pf.forwards {
		tasks = append(tasks, task)
	}
	pf.mu.RUnlock()

	statuses := make([]ForwardStatus, 0, len(tasks))
	for _, task := range tasks {
		task.clientMu.Lock()
		sshAddr := ""
		if task.sshConn != nil {
			sshAddr = task.sshConn.sshAddr()
		}
		statuses = append(statuses, ForwardStatus{
			RuleId: task.ruleId, Direction: task.direction, Port: task.port,
			Listen: task.listenAddr, Target: task.targetAddr,
			SshAddr: sshAddr, LastError: task.lastErr,
		})
		task.clientMu.Unlock()
	}
	return statuses
}

func (pf *PortForwarder) StopAll() {
	pf.cancel()
	pf.mu.Lock()
	tasks := make([]*ForwardTask, 0, len(pf.forwards))
	for _, task := range pf.forwards {
		tasks = append(tasks, task)
	}
	pf.forwards = make(map[int]*ForwardTask)
	pf.mu.Unlock()

	for _, task := range tasks {
		task.closeListener()
		task.closeClient()
		task.connsMu.Lock()
		for conn := range task.connections {
			conn.Close()
		}
		task.connsMu.Unlock()
	}
}

// EvictReconnectOffs 找出所有 reconnectOff=true 的僵尸任务（SSH 认证失败后永远放弃重连），
// 从 forwards map 移除并释放资源。这些任务仍然持有 listener / 可能还有 SSH client，
// 但 keepAliveLoop 已经退出，dialOtherSide 触发重连也会因为 reconnectOff 被跳过。
// 移除后 SelfHealForwards 的主循环能检测到 Status=false，重新 AddForward，reconnectOff 被重置为 false。
// 返回被清理的 ruleId 列表，供调用方打日志。
func (pf *PortForwarder) EvictReconnectOffs() []int {
	pf.mu.RLock()
	var zombies []int
	for id, task := range pf.forwards {
		task.clientMu.Lock()
		off := task.reconnectOff
		task.clientMu.Unlock()
		if off {
			zombies = append(zombies, id)
		}
	}
	pf.mu.RUnlock()

	for _, id := range zombies {
		if err := pf.RemoveForward(id); err != nil {
			slog.Warn("EvictReconnectOffs: RemoveForward 失败", "ruleId", id, "err", err)
		} else {
			slog.Info("已清理僵尸转发（SSH 认证曾失败，自愈将重连）", "ruleId", id)
		}
	}
	return zombies
}

// RecoverForwardsOnBoot 在插件启动阶段恢复所有启用的端口转发规则。
// 对同一 SSH 连接只 dial 一次，多条 rule 共享，避免启动阶段 dial 风暴。
func RecoverForwardsOnBoot(ctx context.Context) {
	rules, err := FindEnabledPortForwardings()
	if err != nil {
		slog.Warn("读取待恢复端口转发失败", "err", err)
		return
	}
	if len(rules) == 0 {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	slog.Info("启动恢复端口转发", "count", len(rules))

	// sshConnId → 预建立的 client，同一 SSH 连接只 dial 一次
	sshClientCache := make(map[int]*ssh.Client)
	// 记录已尝试 dial 但失败的 SSH 连接，避免重复阻塞
	failedConns := make(map[int]bool)

	for i := range rules {
		rule := &rules[i]
		_ = rule.normalize()
		var conn *SshConnection
		var preClient *ssh.Client
		if rule.Direction != DirectionDirect {
			loaded, lerr := FindSshConnByID(rule.SshConnectionId)
			if lerr != nil {
				slog.Warn("端口转发恢复跳过：SSH 连接不存在",
					"ruleId", rule.ID, "name", rule.Name, "err", lerr)
				continue
			}
			conn = loaded

			// 先从缓存取，再决定是否需要 dial
			if cached, ok := sshClientCache[loaded.ID]; ok {
				preClient = cached
			} else if failedConns[loaded.ID] {
				// 同 SSH 连接之前 dial 过失败了，不再重复阻塞
				slog.Debug("端口转发恢复跳过：同一 SSH 连接已确认不可用",
					"ruleId", rule.ID, "name", rule.Name, "sshConnId", loaded.ID)
				continue
			} else {
				client, derr := loaded.dialContext(ctx)
				if derr != nil {
					failedConns[loaded.ID] = true
					slog.Warn("端口转发恢复跳过：SSH 连接不可用",
						"ruleId", rule.ID, "name", rule.Name,
						"sshAddr", loaded.sshAddr(), "err", derr)
					continue
				}
				sshClientCache[loaded.ID] = client
				preClient = client
			}
		}
		if err := GlobalPortForwarder.AddForward(ctx, rule, conn, preClient); err != nil {
			slog.Warn("端口转发恢复失败（后续自愈任务会重试）",
				"ruleId", rule.ID, "name", rule.Name, "err", err)
		} else {
			slog.Info("端口转发已恢复", "ruleId", rule.ID, "name", rule.Name)
		}
	}
}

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

	rules, err := FindEnabledPortForwardings()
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
			loaded, lerr := FindSshConnByID(rule.SshConnectionId)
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

func (task *ForwardTask) track(conn net.Conn) {
	task.connsMu.Lock()
	task.connections[conn] = struct{}{}
	task.connsMu.Unlock()
}

func (task *ForwardTask) untrack(conn net.Conn) {
	task.connsMu.Lock()
	delete(task.connections, conn)
	task.connsMu.Unlock()
}

func (task *ForwardTask) setLastErr(msg string) {
	task.clientMu.Lock()
	task.lastErr = msg
	task.clientMu.Unlock()
}

func (task *ForwardTask) getClient() *ssh.Client {
	task.clientMu.Lock()
	defer task.clientMu.Unlock()
	return task.client
}

func (task *ForwardTask) closeClient() {
	task.clientMu.Lock()
	client := task.client
	task.client = nil
	task.clientMu.Unlock()
	if client != nil {
		client.Close()
	}
}

func (task *ForwardTask) setListener(listener net.Listener) {
	task.listenerMu.Lock()
	task.listener = listener
	task.listenerMu.Unlock()
}

func (task *ForwardTask) getListener() net.Listener {
	task.listenerMu.Lock()
	defer task.listenerMu.Unlock()
	return task.listener
}

func (task *ForwardTask) closeListener() {
	task.listenerMu.Lock()
	listener := task.listener
	task.listener = nil
	task.listenerMu.Unlock()
	if listener != nil {
		listener.Close()
	}
}

func (task *ForwardTask) stopped() bool {
	return task.ctx.Err() != nil
}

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

func (pf *PortForwarder) remoteListenLoop(task *ForwardTask) {
	for {
		if task.stopped() {
			return
		}
		client := task.getClient()
		if client == nil {
			time.Sleep(dialRetryInterval)
			continue
		}
		listener, err := client.Listen("tcp", task.listenAddr)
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

		task.setListener(listener)
		task.setLastErr("")
		slog.Info("SSH 远程监听已建立", "ruleId", task.ruleId, "listen", task.listenAddr)

		pf.serveRemoteListener(task, listener)
		task.setListener(nil)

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
		old.Close()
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

var GlobalPortForwarder = NewPortForwarder()
