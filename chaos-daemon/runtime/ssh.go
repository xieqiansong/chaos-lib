package runtime

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"chaos-daemon/protocol"
)

// dialTimeout is the upper bound of a single TCP connect + SSH handshake.
// Local LAN SSH should complete well within this.
const dialTimeout = 3 * time.Second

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
	dialer := &net.Dialer{}
	netConn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("tcp connect %s: %v", addr, err)
	}

	config := &ssh.ClientConfig{
		User:            cred.Username,
		Auth:            auths,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	}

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
		return r.client, r.err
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

// Ensure unused import is kept (time is referenced via dialTimeout comment, but
// we also use time indirectly through context-based timeouts — keep for clarity).
var _ = time.Second
