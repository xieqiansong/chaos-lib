package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"chaos-daemon/protocol"
)

const (
	connectRetry      = 15 * time.Second
	keepAlivePeriod   = 30 * time.Second
	dialRetryInterval = time.Second
	localDialTimeout  = 5 * time.Second
)

var errTunnelClosed = errors.New("tunnel closed")

// PortForwarder owns all running ForwardTasks.
// Thread-safe: every public method acquires the appropriate lock.
type PortForwarder struct {
	forwards map[int]*ForwardTask
	mu       sync.RWMutex
	ctx      context.Context
	cancel   context.CancelFunc
}

// ForwardTask is one active forwarding rule — holds its own listener,
// SSH client (if needed), and per-connection tracking.
type ForwardTask struct {
	ruleID     int
	name       string
	direction  string
	port       int
	bindAddr   string
	listenAddr string
	targetAddr string
	ssh        *protocol.SSHCredential // nil for direct
	owner      *PortForwarder

	ctx    context.Context
	cancel context.CancelFunc

	listenerMu sync.Mutex
	listener   net.Listener

	clientMu     sync.Mutex
	client       *ssh.Client
	lastErr      string
	reconnectOff bool
	reconnects   int
	startedAt    int64

	connsMu     sync.Mutex
	connections map[net.Conn]struct{}
}

func NewPortForwarder() *PortForwarder {
	ctx, cancel := context.WithCancel(context.Background())
	return &PortForwarder{forwards: make(map[int]*ForwardTask), ctx: ctx, cancel: cancel}
}

// Snapshot returns a read-only view of all running tasks.
// Callers must not modify the returned map or its values.
func (pf *PortForwarder) Snapshot() map[int]*ForwardTask {
	pf.mu.RLock()
	defer pf.mu.RUnlock()
	out := make(map[int]*ForwardTask, len(pf.forwards))
	for k, v := range pf.forwards {
		out[k] = v
	}
	return out
}

// AddForward starts a forwarding rule.
// ctx controls the SSH dial phase; if nil, context.Background() is used.
// preClient is optional — if non-nil and matches the rule's SSH, it avoids
// a redundant dial; pass nil to let the function dial fresh.
func (pf *PortForwarder) AddForward(ctx context.Context, rule protocol.SyncRule, preClient *ssh.Client) error {
	if ctx == nil {
		ctx = context.Background()
	}

	// Normalize direction and bind address
	dir := rule.Direction
	if dir == "" {
		dir = protocol.DirectionLocal
	}
	if dir != protocol.DirectionLocal && dir != protocol.DirectionRemote && dir != protocol.DirectionDirect {
		return fmt.Errorf("invalid direction %q (must be local/remote/direct)", dir)
	}

	bindAddr := strings.TrimSpace(rule.BindAddress)
	if bindAddr == "" {
		switch dir {
		case protocol.DirectionRemote:
			bindAddr = "127.0.0.1"
		case protocol.DirectionDirect:
			bindAddr = "0.0.0.0"
		default:
			bindAddr = "0.0.0.0"
		}
	}

	if rule.Port <= 0 || rule.Port > 65535 {
		return fmt.Errorf("invalid port %d", rule.Port)
	}
	if strings.TrimSpace(rule.TargetHost) == "" {
		return fmt.Errorf("target host is empty")
	}
	if rule.TargetPort <= 0 || rule.TargetPort > 65535 {
		return fmt.Errorf("invalid target port %d", rule.TargetPort)
	}

	listenAddr := net.JoinHostPort(bindAddr, strconv.Itoa(rule.Port))
	targetAddr := net.JoinHostPort(rule.TargetHost, strconv.Itoa(rule.TargetPort))

	// Dedup
	pf.mu.RLock()
	_, exists := pf.forwards[rule.ID]
	pf.mu.RUnlock()
	if exists {
		return fmt.Errorf("rule %d already running", rule.ID)
	}

	// Pre-dial SSH (local / remote only)
	var client *ssh.Client
	if dir != protocol.DirectionDirect {
		if rule.SSH == nil {
			return fmt.Errorf("direction=%s requires SSH credentials", dir)
		}
		if preClient != nil {
			client = preClient
		} else {
			var err error
			client, err = dialSSH(ctx, rule.SSH)
			if err != nil {
				return fmt.Errorf("SSH dial to %s failed: %v", sshAddr(rule.SSH), err)
			}
		}
	}

	// Create listener
	taskCtx, taskCancel := context.WithCancel(pf.ctx)
	task := &ForwardTask{
		ruleID:      rule.ID,
		name:        rule.Name,
		direction:   dir,
		port:        rule.Port,
		bindAddr:    bindAddr,
		listenAddr:  listenAddr,
		targetAddr:  targetAddr,
		ssh:         rule.SSH,
		owner:       pf,
		ctx:         taskCtx,
		cancel:      taskCancel,
		client:      client,
		connections: make(map[net.Conn]struct{}),
		startedAt:   time.Now().Unix(),
	}

	var listener net.Listener
	var err error
	if dir == protocol.DirectionRemote {
		listener, err = client.Listen("tcp", listenAddr)
	} else {
		// Use ListenConfig with SO_REUSEADDR to avoid Windows TIME_WAIT
		// on rapid teardown/rebind cycles (e.g. user toggles switch fast).
		lc := net.ListenConfig{Control: setReuseAddr}
		listener, err = lc.Listen(pf.ctx, "tcp", listenAddr)
	}
	if err != nil {
		task.cancel()
		if client != nil && preClient == nil {
			client.Close()
		}
		return fmt.Errorf("listen %s failed: %v", listenAddr, err)
	}
	task.setListener(listener)

	pf.mu.Lock()
	pf.forwards[rule.ID] = task
	pf.mu.Unlock()

	// Launch loops
	if dir == protocol.DirectionRemote {
		go pf.remoteListenLoop(task)
	} else {
		go pf.localAcceptLoop(task)
	}
	if dir != protocol.DirectionDirect {
		go pf.keepAliveLoop(task)
	}

	slog.Info("forwarder: rule started",
		"ruleId", rule.ID, "dir", dir, "listen", listenAddr,
		"target", targetAddr, "ssh", sshAddr(rule.SSH))
	return nil
}

// RemoveForward tears down one rule and releases all its resources.
func (pf *PortForwarder) RemoveForward(ruleID int) error {
	pf.mu.Lock()
	task, exists := pf.forwards[ruleID]
	if exists {
		delete(pf.forwards, ruleID)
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

	slog.Info("forwarder: rule stopped", "ruleId", ruleID, "dir", task.direction, "listen", task.listenAddr)
	return nil
}

// Status reports whether a rule is running and its last known error.
func (pf *PortForwarder) Status(ruleID int) (bool, string) {
	pf.mu.RLock()
	task, exists := pf.forwards[ruleID]
	pf.mu.RUnlock()
	if !exists {
		return false, ""
	}
	task.clientMu.Lock()
	defer task.clientMu.Unlock()
	return true, task.lastErr
}

// StopAll tears down every rule. Intended for graceful shutdown.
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
	slog.Info("forwarder: all rules stopped", "count", len(tasks))
}

// --- Per-task state helpers -------------------------------------------------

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

func (task *ForwardTask) stopped() bool {
	return task.ctx.Err() != nil
}

// --- Accept / Listen loops -------------------------------------------------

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
			slog.Warn("accept failed", "ruleId", task.ruleID, "listen", task.listenAddr, "err", err)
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
			task.setLastErr(fmt.Sprintf("SSH remote listen %s failed: %v", task.listenAddr, err))
			if isAuthError(err) {
				task.clientMu.Lock()
				task.reconnectOff = true
				task.clientMu.Unlock()
				slog.Error("SSH remote listen auth failed, stopping auto-retry",
					"ruleId", task.ruleID, "listen", task.listenAddr, "err", err)
				return
			}
			slog.Warn("SSH remote listen failed, will retry",
				"ruleId", task.ruleID, "listen", task.listenAddr, "err", err)
			pf.reconnect(task)
			time.Sleep(dialRetryInterval)
			continue
		}

		task.setListener(listener)
		task.setLastErr("")
		slog.Info("SSH remote listen established", "ruleId", task.ruleID, "listen", task.listenAddr)

		pf.serveRemoteListener(task, listener)
		task.setListener(nil)

		if task.stopped() {
			return
		}
		slog.Warn("SSH remote listen broken, rebuilding", "ruleId", task.ruleID, "listen", task.listenAddr)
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

// handleConnection is the bidirectional data pump for a single accepted connection.
func (pf *PortForwarder) handleConnection(task *ForwardTask, listenConn net.Conn) {
	defer func() {
		task.untrack(listenConn)
		listenConn.Close()
	}()

	otherConn, err := task.dialOtherSide()
	if err != nil {
		task.setLastErr(err.Error())
		slog.Warn("dial other side failed",
			"ruleId", task.ruleID, "dir", task.direction,
			"target", task.targetAddr, "err", err)
		return
	}
	defer otherConn.Close()

	task.setLastErr("")

	done := make(chan struct{}, 2)
	go func() {
		if _, err := io.Copy(otherConn, listenConn); err != nil && err != io.EOF {
			slog.Warn("forward broken (in->out)", "ruleId", task.ruleID, "err", err)
		}
		done <- struct{}{}
	}()
	go func() {
		if _, err := io.Copy(listenConn, otherConn); err != nil && err != io.EOF {
			slog.Warn("forward broken (out->in)", "ruleId", task.ruleID, "err", err)
		}
		done <- struct{}{}
	}()
	<-done
}

// --- Dial helpers ---------------------------------------------------------

func (task *ForwardTask) dialOtherSide() (net.Conn, error) {
	if task.direction == protocol.DirectionLocal {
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

// --- Keepalive + Reconnect ------------------------------------------------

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
			slog.Warn("SSH keepalive failed, reconnecting", "ruleId", task.ruleID, "err", err)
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

	client, err := dialSSH(context.Background(), task.ssh)
	if err != nil {
		task.setLastErr(err.Error())
		if isAuthError(err) {
			task.clientMu.Lock()
			task.reconnectOff = true
			task.clientMu.Unlock()
			slog.Error("SSH reconnect auth failed, giving up",
				"ruleId", task.ruleID, "ssh", sshAddr(task.ssh), "err", err)
			return
		}
		slog.Warn("SSH reconnect failed, will retry", "ruleId", task.ruleID, "err", err)
		return
	}

	task.clientMu.Lock()
	old := task.client
	task.client = client
	task.reconnectOff = false
	task.reconnects++
	task.clientMu.Unlock()

	if task.direction == protocol.DirectionRemote {
		task.closeListener()
	}
	if old != nil {
		old.Close()
	}
	task.setLastErr("")
	slog.Info("SSH tunnel reconnected", "ruleId", task.ruleID, "dir", task.direction)
}

func isAuthError(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "unable to authenticate") ||
		strings.Contains(msg, "no supported methods remain") ||
		strings.Contains(msg, "parse private key") ||
		strings.Contains(msg, "no private key") ||
		strings.Contains(msg, "no password")
}
