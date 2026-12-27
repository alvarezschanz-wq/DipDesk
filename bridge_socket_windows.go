package main

import (
	"errors"

	"golang.org/x/sys/windows"
)

// Winsock can report either a reset by the peer or an abort by the
// local network stack when a bridge rejects a fresh TCP connection.
// Both are distinct from timeouts, refused dials, and other errors.
func bridgeSocketHungUp(err error) bool {
	return errors.Is(err, windows.WSAECONNRESET) ||
		errors.Is(err, windows.WSAECONNABORTED)
}
