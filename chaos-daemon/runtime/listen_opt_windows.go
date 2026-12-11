//go:build windows

package runtime

import (
	"syscall"
)

// setReuseAddr is the net.ListenConfig.Control callback on Windows.
// Sets SO_REUSEADDR on the listener before bind so that rapid
// RemoveForward → AddForward on the same local port succeeds.
// Without this, Windows keeps TIME_WAIT for ~2s and bind fails.
func setReuseAddr(network, address string, c syscall.RawConn) error {
	return c.Control(func(fd uintptr) {
		_ = syscall.SetsockoptInt(syscall.Handle(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
	})
}
