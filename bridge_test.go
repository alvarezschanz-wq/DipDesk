package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

func freePort(t *testing.T) int {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func TestBridgeWiFi(t *testing.T) {
	bridgeTCP, bridgeUDP = freePort(t), freePort(t)
	bridgeProbe = []string{"127.0.0.1"}
	go runFakeBridge(true, false)

	var e portEntry
	for i := 0; i < 40 && e.Name == ""; i++ {
		for _, p := range finder.list() {
			if p.Bridge && strings.HasPrefix(p.Name, "wifi:") {
				e = p
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if e.Name == "" || !e.H4 || e.Label != "DipDesk-FAKE by Wi-Fi (127.0.0.1)" {
		t.Fatalf("bridge not found: %+v", e)
	}

	p, err := openWireless(e.Name)
	if err != nil {
		t.Fatal(err)
	}
	dev, err := openDevice(p, wirelessLabel(e.Name))
	if err != nil {
		t.Fatal(err)
	}
	s11, s21, err := dev.Scan(context.Background(), 1e6, 30e6, 401, 1, false, true, nil)
	if err != nil || len(s11) != 401 || len(s21) != 401 {
		t.Fatalf("scan: %v %d %d", err, len(s11), len(s21))
	}

	// A second program is turned away while the first has it.
	time.Sleep(2500 * time.Millisecond) // the bridge's next reply says busy
	if b, ok := finder.entry(e.Name); !ok || !b.Busy || b.H4 {
		t.Fatalf("not shown busy: %+v", b)
	}
	if _, err := openWireless(e.Name); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Fatalf("busy bridge: %v", err)
	}
	finder.mu.Lock()
	delete(finder.seen, e.Name) // as if typed in by hand
	finder.mu.Unlock()
	p2, err := openWireless(e.Name)
	if err != nil {
		t.Fatal(err)
	}
	if second, err := openDevice(p2, "x"); err == nil {
		second.Close()
		t.Fatal("unexpected second client accepted")
	} else if !strings.Contains(hungUp(err).Error(), "hung up") {
		t.Fatalf("second client: %v", err)
	}
	// Rejecting the second connection must not disrupt the first client.
	s11, s21, err = dev.Scan(context.Background(), 1e6, 30e6, 101, 1, false, true, nil)
	if err != nil || len(s11) != 101 || len(s21) != 101 {
		t.Fatalf("first client after rejection: %v %d %d", err, len(s11), len(s21))
	}

	dev.Close()
	time.Sleep(300 * time.Millisecond)
	p3, err := openWireless(e.Name)
	if err != nil {
		t.Fatal(err)
	}
	dev3, err := openDevice(p3, "x")
	if err != nil {
		t.Fatalf("after release: %v", err)
	}
	dev3.Close()
}

func TestBridgeReply(t *testing.T) {
	e, ok := parseBridgeReply("DIPDESK name=DipDesk-1A2B nano=1 busy=0 tcp=5025 version=1.0\n", "192.168.4.1")
	if !ok || e.Name != "wifi:192.168.4.1" || !e.H4 || e.Label != "DipDesk-1A2B by Wi-Fi (192.168.4.1)" {
		t.Fatalf("%+v", e)
	}
	e, _ = parseBridgeReply("DIPDESK name=X nano=0 busy=0 tcp=6000 version=1.0", "10.0.0.9")
	if e.Name != "wifi:10.0.0.9:6000" || e.H4 || e.Nano {
		t.Fatalf("%+v", e)
	}
	if _, ok := parseBridgeReply("HELLO", "1.2.3.4"); ok {
		t.Fatal("took a stranger's reply")
	}
}

// Model the error wrapping from net.Conn through Device.read/write.
func wrappedBridgeSocketError(err error) error {
	return fmt.Errorf("lost the link to the NanoVNA: %w", &net.OpError{
		Op: "read", Net: "tcp", Err: &os.SyscallError{Syscall: "recv", Err: err},
	})
}

func requireBridgeHungUp(t *testing.T, cause error) {
	t.Helper()
	err := wrappedBridgeSocketError(cause)
	got := hungUp(err)
	if got == nil || !strings.Contains(got.Error(), "the bridge hung up:") || !errors.Is(got, cause) {
		t.Fatalf("hang-up diagnostic/cause for %v: %v", cause, got)
	}
}

func TestBridgeHungUp(t *testing.T) {
	for _, cause := range []error{io.EOF, errBridgeGone} {
		requireBridgeHungUp(t, cause)
	}
	// A timeout, cancellation, or arbitrary error is not a busy bridge.
	// A textual fragment alone must not classify it as a TCP reset.
	for _, cause := range []error{
		os.ErrDeadlineExceeded, context.Canceled, net.ErrClosed,
		errors.New("unrelated connection reset configuration"),
	} {
		err := wrappedBridgeSocketError(cause)
		if got := hungUp(err); got != err {
			t.Fatalf("unrelated error was modified: %v -> %v", err, got)
		}
	}
	if hungUp(nil) != nil {
		t.Fatal("nil error was changed")
	}
}
