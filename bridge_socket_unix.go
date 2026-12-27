//go:build unix

package main

import (
	"errors"
	"syscall"
)

// A fresh TCP link closed by the bridge may fail on either read or
// write. Check OS error codes even when net.OpError wraps them.
func bridgeSocketHungUp(err error) bool {
	return errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.ECONNABORTED) ||
		errors.Is(err, syscall.EPIPE)
}
