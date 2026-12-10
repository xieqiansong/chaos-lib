package portfwd

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// dialTimeout 是单次 TCP+SSH 握手的总超时。
// 本机 SSH 连接应秒级建立，3s 已足够容忍偶发延迟。
const dialTimeout = 3 * time.Second

func (conn *SshConnection) authMethods() ([]ssh.AuthMethod, error) {
	switch conn.AuthType {
	case AuthTypeKey:
		if strings.TrimSpace(conn.PrivateKey) == "" {
			return nil, fmt.Errorf("未配置私钥")
		}
		var (
			signer ssh.Signer
			err    error
		)
		if conn.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(conn.PrivateKey), []byte(conn.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(conn.PrivateKey))
		}
		if err != nil {
			return nil, fmt.Errorf("解析私钥失败: %v", err)
		}
		return []ssh.AuthMethod{ssh.PublicKeys(signer)}, nil
	default:
		if conn.Password == "" {
			return nil, fmt.Errorf("未配置密码")
		}
		return []ssh.AuthMethod{ssh.Password(conn.Password)}, nil
	}
}

// dial 与 dialContext(ctx, dialTimeout) 等价，保留用于未携带 context 的调用点。
func (conn *SshConnection) dial() (*ssh.Client, error) {
	ctx, cancel := context.WithTimeout(context.Background(), dialTimeout)
	defer cancel()
	return conn.dialContext(ctx)
}

// dialContext 允许外部 context 打断 TCP 连接建立和 SSH 握手，
// 配合 scheduler 的超时机制防止 dial 长时间阻塞自愈任务。
func (conn *SshConnection) dialContext(ctx context.Context) (*ssh.Client, error) {
	auths, err := conn.authMethods()
	if err != nil {
		return nil, err
	}

	// 用 net.Dialer.DialContext 让 TCP 连接阶段可被取消
	dialer := &net.Dialer{}
	netConn, err := dialer.DialContext(ctx, "tcp", conn.sshAddr())
	if err != nil {
		return nil, err
	}

	config := &ssh.ClientConfig{
		User:            conn.Username,
		Auth:            auths,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	}

	// SSH handshake 本身不接受 ctx，放到 goroutine 里并通过 select 监听 ctx.Done
	type result struct {
		client *ssh.Client
		err    error
	}
	done := make(chan result, 1)
	go func() {
		clientConn, chans, reqs, derr := ssh.NewClientConn(netConn, conn.sshAddr(), config)
		if derr != nil {
			// 握手失败也要关闭底层连接，防止资源泄漏
			netConn.Close()
			done <- result{nil, derr}
			return
		}
		done <- result{ssh.NewClient(clientConn, chans, reqs), nil}
	}()

	select {
	case <-ctx.Done():
		// ctx 被取消（超时或主动中断），关闭底层连接使 handshake goroutine 退出
		netConn.Close()
		return nil, ctx.Err()
	case r := <-done:
		return r.client, r.err
	}
}
