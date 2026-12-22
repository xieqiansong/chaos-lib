package portfwd

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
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

// sshClientAPI 抽象转发过程中对 SSH client 的最小能力集合，便于状态机测试注入假实现。
// *ssh.Client 满足该接口。
type sshClientAPI interface {
	Dial(network, addr string) (net.Conn, error)
	Listen(network, addr string) (net.Listener, error)
	Close() error
	SendRequest(name string, wantReply bool, payload []byte) (bool, []byte, error)
}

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
	client       sshClientAPI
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
	if err := pf.canAdd(rule); err != nil {
		return err
	}

	var client sshClientAPI
	ownsClient := false
	if rule.Direction != DirectionDirect {
		if sshConn == nil {
			return fmt.Errorf("请选择 SSH 连接")
		}
		if preClient != nil {
			client = preClient
		} else {
			c, err := sshConn.dialContext(ctx)
			if err != nil {
				return fmt.Errorf("SSH 连接失败: %v", err)
			}
			client = c
			ownsClient = true
		}
	}
	return pf.startTask(rule, sshConn, client, ownsClient)
}

// addForwardWithClient 供测试注入假 sshClientAPI（不经过真实 dial）。
func (pf *PortForwarder) addForwardWithClient(rule *PortForwarding, sshConn *SshConnection, client sshClientAPI) error {
	if err := pf.canAdd(rule); err != nil {
		return err
	}
	return pf.startTask(rule, sshConn, client, false)
}

// canAdd 做入表前校验：归一化规则、拒绝重复 ruleId、拒绝本机监听端口冲突。
func (pf *PortForwarder) canAdd(rule *PortForwarding) error {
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
	return nil
}

// startTask 创建任务、建立监听并启动转发循环。client 为 nil 表示 direct 模式。
// ownsClient 表示出错时是否关闭 client（自建连接需要关闭，外部传入的 preClient 由调用方负责）。
func (pf *PortForwarder) startTask(rule *PortForwarding, sshConn *SshConnection, client sshClientAPI, ownsClient bool) error {
	taskCtx, taskCancel := context.WithCancel(pf.ctx)
	task := &ForwardTask{
		ruleId: rule.ID, direction: rule.Direction, port: rule.Port,
		bindAddr: rule.BindAddress, listenAddr: rule.listenAddr(), targetAddr: rule.targetAddr(),
		sshConn: sshConn, owner: pf,
		ctx: taskCtx, cancel: taskCancel,
		client:      client,
		connections: make(map[net.Conn]struct{}),
	}

	var (
		listener net.Listener
		err      error
	)
	if rule.Direction == DirectionRemote {
		listener, err = client.Listen("tcp", task.listenAddr)
		if err != nil {
			taskCancel()
			if client != nil && ownsClient {
				_ = client.Close()
			}
			return fmt.Errorf("在 SSH 服务器侧监听 %s 失败: %v", task.listenAddr, err)
		}
	} else {
		listener, err = net.Listen("tcp", task.listenAddr)
		if err != nil {
			taskCancel()
			if client != nil && ownsClient {
				_ = client.Close()
			}
			return fmt.Errorf("监听本机端口 %d 失败: %v", rule.Port, err)
		}
	}
	task.setListener(listener)

	pf.mu.Lock()
	if _, dup := pf.forwards[rule.ID]; dup {
		pf.mu.Unlock()
		taskCancel()
		task.closeListener()
		if client != nil && ownsClient {
			_ = client.Close()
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

func (task *ForwardTask) getClient() sshClientAPI {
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
		_ = client.Close()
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
		_ = listener.Close()
	}
}

func (task *ForwardTask) stopped() bool {
	return task.ctx.Err() != nil
}

var GlobalPortForwarder = NewPortForwarder()
