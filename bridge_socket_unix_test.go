//go:build unix

package main

import (
	"syscall"
	"testing"
)

func TestBridgeSocketHungUpUnix(t *testing.T) {
	for _, cause := range []error{syscall.ECONNABORTED, syscall.ECONNRESET, syscall.EPIPE} {
		requireBridgeHungUp(t, cause)
	}
	for _, cause := range []error{syscall.ECONNREFUSED, syscall.ETIMEDOUT, syscall.ENETUNREACH} {
		err := wrappedBridgeSocketError(cause)
		if got := hungUp(err); got != err {
			t.Fatalf("unrelated socket error was modified: %v", got)
		}
	}
}
