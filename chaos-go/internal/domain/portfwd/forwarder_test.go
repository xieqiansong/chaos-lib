package portfwd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

	"chaos-go/internal/framework/crud"
)

func freeTCPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("alloc free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func startEchoServer(t *testing.T) (host string, port int, stop func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("echo listen: %v", err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}(c)
		}
	}()
	addr := ln.Addr().(*net.TCPAddr)
	return "127.0.0.1", addr.Port, func() {
		_ = ln.Close()
		<-done
	}
}

func dialEcho(t *testing.T, addr string, payload string) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("dial %s: %v", addr, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte(payload)); err != nil {
		t.Fatalf("write: %v", err)
	}
	buf := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatalf("read echo: %v", err)
	}
	if string(buf) != payload {
		t.Fatalf("echo = %q, want %q", buf, payload)
	}
}

func TestDirectForwarderLifecycle(t *testing.T) {
	targetHost, targetPort, stopEcho := startEchoServer(t)
	defer stopEcho()

	pf := NewPortForwarder()
	defer pf.StopAll()

	port := freeTCPPort(t)
	rule := &PortForwarding{
		BaseModel:   crud.BaseModel{ID: 7},
		Name:        "direct-test",
		Direction:   DirectionDirect,
		BindAddress: "127.0.0.1",
		Port:        port,
		TargetHost:  targetHost,
		TargetPort:  targetPort,
	}
	if err := pf.AddForward(context.Background(), rule, nil, nil); err != nil {
		t.Fatalf("AddForward: %v", err)
	}
	if running, lastErr := pf.Status(rule.ID); !running || lastErr != "" {
		t.Fatalf("Status = %v, %q; want true, empty", running, lastErr)
	}
	if statuses := pf.ListForwards(); len(statuses) != 1 || statuses[0].RuleId != rule.ID {
		t.Fatalf("ListForwards = %+v", statuses)
	}

	// 数据面：经本地监听转发到 echo 目标
	dialEcho(t, net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), "ping-direct")

	// 重复添加同一规则被拒绝
	if err := pf.AddForward(context.Background(), rule, nil, nil); err == nil || err.Error() != "该端口转发已启动" {
		t.Fatalf("重复添加应报错，得到 %v", err)
	}

	// 同端口冲突
	other := &PortForwarding{
		BaseModel:   crud.BaseModel{ID: 8},
		Name:        "conflict",
		Direction:   DirectionDirect,
		BindAddress: "127.0.0.1",
		Port:        port,
		TargetHost:  targetHost,
		TargetPort:  targetPort,
	}
	if err := pf.AddForward(context.Background(), other, nil, nil); err == nil || err.Error() != "本机端口 "+strconv.Itoa(port)+" 已在其他转发中使用" {
		t.Fatalf("端口冲突应报错，得到 %v", err)
	}

	// 移除后停止监听
	if err := pf.RemoveForward(rule.ID); err != nil {
		t.Fatalf("RemoveForward: %v", err)
	}
	if running, _ := pf.Status(rule.ID); running {
		t.Fatalf("移除后 Status 应为 false")
	}
	if conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 500*time.Millisecond); err == nil {
		_ = conn.Close()
		t.Fatalf("移除后监听端口仍可连接")
	}
	if err := pf.RemoveForward(rule.ID); err != nil {
		t.Fatalf("重复 RemoveForward 应幂等，得到 %v", err)
	}

	// StopAll 清理所有任务
	port2 := freeTCPPort(t)
	rule2 := &PortForwarding{
		BaseModel:   crud.BaseModel{ID: 9},
		Name:        "stopall",
		Direction:   DirectionDirect,
		BindAddress: "127.0.0.1",
		Port:        port2,
		TargetHost:  targetHost,
		TargetPort:  targetPort,
	}
	if err := pf.AddForward(context.Background(), rule2, nil, nil); err != nil {
		t.Fatalf("AddForward 2: %v", err)
	}
	pf.StopAll()
	if running, _ := pf.Status(rule2.ID); running {
		t.Fatalf("StopAll 后 Status 应为 false")
	}
}

func TestAddForwardValidation(t *testing.T) {
	pf := NewPortForwarder()
	defer pf.StopAll()

	badDir := &PortForwarding{BaseModel: crud.BaseModel{ID: 1}, Direction: "bogus"}
	if err := pf.AddForward(context.Background(), badDir, nil, nil); err == nil {
		t.Fatalf("非法方向应报错")
	}

	local := &PortForwarding{
		BaseModel: crud.BaseModel{ID: 2}, Direction: DirectionLocal,
		BindAddress: "127.0.0.1", Port: freeTCPPort(t), TargetHost: "127.0.0.1", TargetPort: 80,
	}
	if err := pf.AddForward(context.Background(), local, nil, nil); err == nil || err.Error() != "请选择 SSH 连接" {
		t.Fatalf("local 缺少 SSH 连接应报错，得到 %v", err)
	}

	if got := isAuthError(io.ErrUnexpectedEOF); got {
		t.Fatalf("普通错误不应判为认证错误")
	}
	if !isAuthError(errors.New("ssh: handshake failed: unable to authenticate")) {
		t.Fatalf("认证错误应被识别")
	}
}

type fakeSSHClient struct {
	mu         sync.Mutex
	dials      int
	listens    int
	closed     bool
	dialFunc   func(network, addr string) (net.Conn, error)
	listenFunc func(network, addr string) (net.Listener, error)
}

func (f *fakeSSHClient) Dial(network, addr string) (net.Conn, error) {
	f.mu.Lock()
	f.dials++
	f.mu.Unlock()
	if f.dialFunc != nil {
		return f.dialFunc(network, addr)
	}
	return nil, errors.New("fake dial not implemented")
}

func (f *fakeSSHClient) Listen(network, addr string) (net.Listener, error) {
	f.mu.Lock()
	f.listens++
	f.mu.Unlock()
	if f.listenFunc != nil {
		return f.listenFunc(network, addr)
	}
	return nil, errors.New("fake listen not implemented")
}

func (f *fakeSSHClient) Close() error {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	return nil
}

func (f *fakeSSHClient) SendRequest(name string, wantReply bool, payload []byte) (bool, []byte, error) {
	return true, nil, nil
}

func TestLocalForwardViaFakeSSH(t *testing.T) {
	port := freeTCPPort(t)
	pf := NewPortForwarder()
	defer pf.StopAll()

	fake := &fakeSSHClient{}
	fake.dialFunc = func(network, addr string) (net.Conn, error) {
		if addr != "internal:8080" {
			return nil, fmt.Errorf("unexpected dial addr %s", addr)
		}
		c1, c2 := net.Pipe()
		go func() {
			defer c2.Close()
			_, _ = io.Copy(c2, c2)
		}()
		return c1, nil
	}

	rule := &PortForwarding{
		BaseModel:   crud.BaseModel{ID: 21},
		Name:        "fake-local",
		Direction:   DirectionLocal,
		BindAddress: "127.0.0.1",
		Port:        port,
		TargetHost:  "internal",
		TargetPort:  8080,
	}
	if err := pf.addForwardWithClient(rule, &SshConnection{Host: "fake", Port: 22}, fake); err != nil {
		t.Fatalf("addForwardWithClient: %v", err)
	}

	dialEcho(t, net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), "ping-local")

	fake.mu.Lock()
	dials := fake.dials
	fake.mu.Unlock()
	if dials == 0 {
		t.Fatalf("fake SSH Dial 未调用")
	}

	if err := pf.RemoveForward(rule.ID); err != nil {
		t.Fatalf("RemoveForward: %v", err)
	}
	fake.mu.Lock()
	closed := fake.closed
	fake.mu.Unlock()
	if !closed {
		t.Fatalf("移除转发应关闭 SSH client")
	}
}

func TestRemoteForwardViaFakeSSH(t *testing.T) {
	targetHost, targetPort, stopEcho := startEchoServer(t)
	defer stopEcho()

	pf := NewPortForwarder()
	defer pf.StopAll()

	var (
		lnMu     sync.Mutex
		remoteLn net.Listener
	)
	fake := &fakeSSHClient{}
	fake.listenFunc = func(network, addr string) (net.Listener, error) {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return nil, err
		}
		lnMu.Lock()
		remoteLn = ln
		lnMu.Unlock()
		return ln, nil
	}

	rule := &PortForwarding{
		BaseModel:   crud.BaseModel{ID: 22},
		Name:        "fake-remote",
		Direction:   DirectionRemote,
		BindAddress: "127.0.0.1",
		Port:        freeTCPPort(t),
		TargetHost:  targetHost,
		TargetPort:  targetPort,
	}
	if err := pf.addForwardWithClient(rule, &SshConnection{Host: "fake", Port: 22}, fake); err != nil {
		t.Fatalf("addForwardWithClient: %v", err)
	}

	lnMu.Lock()
	ln := remoteLn
	lnMu.Unlock()
	if ln == nil {
		t.Fatalf("fake SSH Listen 未调用")
	}

	// 修复前 remoteListenLoop 会再次 Listen，导致一次转发调用两次 Listen
	dialEcho(t, ln.Addr().String(), "ping-remote")

	fake.mu.Lock()
	listens := fake.listens
	fake.mu.Unlock()
	if listens != 1 {
		t.Fatalf("远程转发 SSH Listen 应只调用 1 次，实际 %d", listens)
	}

	if err := pf.RemoveForward(rule.ID); err != nil {
		t.Fatalf("RemoveForward: %v", err)
	}
	if running, _ := pf.Status(rule.ID); running {
		t.Fatalf("移除后 Status 应为 false")
	}
}
