//go:build !unix && !windows

package main

// EOF and errBridgeGone remain handled in hungUp on other platforms.
func bridgeSocketHungUp(error) bool { return false }
