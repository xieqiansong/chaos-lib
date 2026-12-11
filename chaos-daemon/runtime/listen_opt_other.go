//go:build !windows

package runtime

import (
	"context"
	"syscall"
)

// setReuseAddr is the net.ListenConfig.Control callback on non-Windows platforms.
// SO_REUSEADDR avoids TIME_WAIT issues on rapid listener teardown/bind cycles.
func setReuseAddr(network, address string, c syscall.RawConn) error {
	return c.Control(func(fd uintptr) {
		_ = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
	})
}

// suppress unused import warnings on non-Windows (context imported by ListenConfig)
var _ = context.Background
