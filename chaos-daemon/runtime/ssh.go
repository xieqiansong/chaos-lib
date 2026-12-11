package runtime

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"chaos-daemon/protocol"
	"golang.org/x/crypto/ssh"
)

const (
	// dialTimeout 是 TCP 建连的上界。
	dialTimeout = 3 * time.Second
	// handshakeTimeout 是 SSH 握手（等待对端 banner / 密钥交换）的上界。
	// 目标端口可能只接受 TCP 却永远不发 banner，没有该超时会永久阻塞。
	handshakeTimeout = 5 * time.Second
)

// dialSSH opens a new SSH client from a pure credential snapshot.
// No dependency on chaos-go's framework, DB, or config — only stdlib
// and golang.org/x/crypto/ssh.
func dialSSH(ctx context.Context, cred *protocol.SSHCredential) (*ssh.Client, error) {
	if cred == nil {
		return nil, fmt.Errorf("nil SSH credentials")
	}
	if strings.TrimSpace(cred.Host) == "" {
		return nil, fmt.Errorf("SSH host is empty")
	}
	if cred.Port <= 0 {
		cred.Port = 22
	}
	if strings.TrimSpace(cred.Username) == "" {
		return nil, fmt.Errorf("SSH username is empty")
	}

	auths, err := buildAuthMethods(cred)
	if err != nil {
		return nil, err
	}

	addr := net.JoinHostPort(cred.Host, strconv.Itoa(cred.Port))

	// net.Dialer.DialContext lets us cancel the TCP phase
	dialer := &net.Dialer{Timeout: dialTimeout}
	netConn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("tcp connect %s: %v", addr, err)
	}

	config := &ssh.ClientConfig{
		User:            cred.Username,
		Auth:            auths,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	}

	// 握手阶段同样需要上界：仅靠 ctx 只能覆盖“调用方显式取消”的情况，
	// 而 Reconcile / reconnect 传的是不会过期的 context。
	_ = netConn.SetDeadline(time.Now().Add(handshakeTimeout))

	// ssh.NewClientConn does not accept ctx — wrap in goroutine + select
	type result struct {
		client *ssh.Client
		err    error
	}
	done := make(chan result, 1)
	go func() {
		clientConn, chans, reqs, derr := ssh.NewClientConn(netConn, addr, config)
		if derr != nil {
			netConn.Close()
			done <- result{nil, derr}
			return
		}
		done <- result{ssh.NewClient(clientConn, chans, reqs), nil}
	}()

	select {
	case <-ctx.Done():
		// Closing netConn aborts the handshake goroutine
		netConn.Close()
		return nil, ctx.Err()
	case r := <-done:
		if r.err != nil {
			return nil, r.err
		}
		// 握手成功后必须清掉 deadline，否则会中断后续隧道数据转发。
		_ = netConn.SetDeadline(time.Time{})
		return r.client, nil
	}
}

func buildAuthMethods(cred *protocol.SSHCredential) ([]ssh.AuthMethod, error) {
	if cred.AuthType == "key" {
		if strings.TrimSpace(cred.PrivateKey) == "" {
			return nil, fmt.Errorf("no private key configured")
		}
		var signer ssh.Signer
		var err error
		if cred.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(cred.PrivateKey), []byte(cred.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(cred.PrivateKey))
		}
		if err != nil {
			return nil, fmt.Errorf("parse private key: %v", err)
		}
		return []ssh.AuthMethod{ssh.PublicKeys(signer)}, nil
	}

	// default: password
	if cred.Password == "" {
		return nil, fmt.Errorf("no password configured")
	}
	return []ssh.AuthMethod{ssh.Password(cred.Password)}, nil
}

// sshAddr returns host:port for log messages (receiver-safe when cred is nil).
func sshAddr(cred *protocol.SSHCredential) string {
	if cred == nil {
		return ""
	}
	port := cred.Port
	if port <= 0 {
		port = 22
	}
	return net.JoinHostPort(cred.Host, strconv.Itoa(port))
}
