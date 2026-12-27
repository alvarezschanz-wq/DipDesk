package main

import (
	"testing"

	"golang.org/x/sys/windows"
)

func TestBridgeSocketHungUpWindows(t *testing.T) {
	// GH Actions Windows reported WSAECONNABORTED (10053) for the
	// rejected second client. WSAECONNRESET (10054) is also possible.
	for _, cause := range []error{windows.WSAECONNABORTED, windows.WSAECONNRESET} {
		requireBridgeHungUp(t, cause)
	}
	for _, cause := range []error{windows.WSAECONNREFUSED, windows.WSAETIMEDOUT, windows.WSAENETUNREACH} {
		err := wrappedBridgeSocketError(cause)
		if got := hungUp(err); got != err {
			t.Fatalf("unrelated Winsock error was modified: %v", got)
		}
	}
}
