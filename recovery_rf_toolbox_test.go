package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// A malformed but fully framed scan must be discarded, not partially
// averaged. A later request verifies ping/RAW and starts with a fresh grid.
type rfFaultPort struct {
	Port
	reply []byte
	fault string
	scans int
}

func (p *rfFaultPort) Write(b []byte) (int, error) {
	if strings.HasPrefix(string(b), "scan ") {
		p.scans++
		if p.fault != "" {
			p.reply = []byte(p.fault)
			p.fault = ""
			return len(b), nil
		}
	}
	return p.Port.Write(b)
}
func (p *rfFaultPort) Read(b []byte) (int, error) {
	if len(p.reply) > 0 {
		n := copy(b, p.reply)
		p.reply = p.reply[n:]
		return n, nil
	}
	return p.Port.Read(b)
}
func TestDD4FramedFailureAndRecovery(t *testing.T) {
	for _, fault := range []string{"ERR: RF error; scan discarded\r\nch> ", "1000000 0 0\r\nch> "} {
		p := &rfFaultPort{Port: newSimRFToolbox(false), fault: fault}
		d, e := openDevice(p, "SIM")
		if e != nil {
			t.Fatal(e)
		}
		f, x, y, e := d.ScanGrid(context.Background(), 1e6, 2e6, 401, 2, true, true, nil)
		if e == nil || f != nil || x != nil || y != nil || d.Dead() != nil || p.scans != 1 {
			t.Fatal("framed failure", e, p.scans)
		}
		f, x, y, e = d.ScanGrid(context.Background(), 1e6, 2e6, 101, 1, true, true, nil)
		if e != nil || len(f) != 101 || len(x) != 101 || len(y) != 101 || p.scans != 2 {
			t.Fatal("fresh sweep failed", e)
		}
		d.Close()
	}
	p := &rfFaultPort{Port: newSimRFToolbox(false), fault: "ch> ch> "}
	d, e := openDevice(p, "SIM")
	if e != nil {
		t.Fatal(e)
	}
	defer d.Close()
	if _, _, _, e = d.ScanGrid(context.Background(), 1e6, 2e6, 101, 1, true, true, nil); e == nil || d.Dead() == nil {
		t.Fatal("ambiguous reply accepted")
	}
	if _, _, _, e = d.ScanGrid(context.Background(), 1e6, 2e6, 101, 1, true, true, nil); e == nil || p.scans != 1 {
		t.Fatal("scanned ambiguous stream")
	}
}

type rfDripPort struct{}

func (rfDripPort) Write(b []byte) (int, error) { return len(b), nil }
func (rfDripPort) Read(b []byte) (int, error) {
	time.Sleep(time.Millisecond)
	b[0] = 'x'
	return 1, nil
}
func (rfDripPort) Close() error { return nil }
func TestDD4AbsoluteDeadline(t *testing.T) {
	d := &Device{port: rfDripPort{}, rfToolbox: true}
	start := time.Now()
	if _, e := d.rfCommand("ping", 15*time.Millisecond); e == nil || d.dead == nil {
		t.Fatal("unbounded stream accepted")
	}
	if time.Since(start) > time.Second {
		t.Fatal("deadline not bounded")
	}
}

type rfGatePort struct {
	Port
	entered, release chan struct{}
	scans            int
}

func (p *rfGatePort) Write(b []byte) (int, error) {
	if strings.HasPrefix(string(b), "scan ") {
		p.scans++
		if p.scans == 1 {
			close(p.entered)
			<-p.release
		}
	}
	return p.Port.Write(b)
}
func TestDD4DisconnectAtBoundary(t *testing.T) {
	s := newSimRFToolbox(false)
	p := &rfGatePort{Port: s, entered: make(chan struct{}), release: make(chan struct{})}
	d, e := openDevice(p, "SIM")
	if e != nil {
		t.Fatal(e)
	}
	result := make(chan error, 1)
	closed := make(chan struct{})
	go func() {
		f, x, y, e := d.ScanGrid(context.Background(), 1e6, 2e6, 801, 4, true, true, nil)
		if f != nil || x != nil || y != nil {
			result <- errors.New("returned partial sweep")
			return
		}
		result <- e
	}()
	<-p.entered
	go func() { d.Close(); close(closed) }()
	deadline := time.Now().Add(time.Second)
	for !d.rfClosing.Load() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	requested := d.rfClosing.Load()
	close(p.release)
	if !requested {
		t.Fatal("close failed to signal pending sweep")
	}
	if e := <-result; !errors.Is(e, errRFClosing) {
		t.Fatal(e)
	}
	<-closed
	if p.scans != 1 || !s.closed {
		t.Fatal("continued a segmented sweep after disconnect")
	}
	d.Close()
}
func TestDD4RAWDriftAndPersistentLoss(t *testing.T) {
	a := rfToolDemo(t)
	cal := rfToolCal(t, a, "HF", hfLo, hfHi, 401, false)
	s := a.sim
	s.mu.Lock()
	s.calOn = true
	s.mu.Unlock()
	if _, e := a.apiSweep(rfToolReq(`{"f0":1500000,"f1":31000000,"points":401}`)); e == nil || !strings.Contains(e.Error(), "RAW state changed") {
		t.Fatal("RAW drift accepted", e)
	}
	for i := 0; i < 2; i++ {
		v, e := a.apiState(nil)
		if e != nil {
			t.Fatal(e)
		}
		st := v.(map[string]any)
		if st["connected"] != false || st["lostRF"] != true || !strings.Contains(st["lost"].(string), "RAW state changed") {
			t.Fatal(st)
		}
	}
	if _, e := a.apiConnect(rfToolReq(`{"port":"demo-rf-toolbox"}`)); e != nil {
		t.Fatal(e)
	}
	a.sim.slow = false
	if a.rfCalActive[cal.ID] || len(a.cals) != 1 {
		t.Fatal("calibration not safely preserved as inactive")
	}
	if st, _ := a.apiState(nil); st.(map[string]any)["lost"] != nil {
		t.Fatal("stale loss after reconnect")
	}
}
func TestDD4CalibrationChangedDuringSweep(t *testing.T) {
	a := rfToolDemo(t)
	c := rfToolCal(t, a, "HF", hfLo, hfHi, 401, false)
	p := &rfGatePort{Port: a.dev.port, entered: make(chan struct{}), release: make(chan struct{})}
	a.dev.port = p
	done := make(chan error, 1)
	go func() {
		v, e := a.apiSweep(rfToolReq(`{"f0":1500000,"f1":31000000,"points":401}`))
		if v != nil {
			done <- errors.New("stale sweep result accepted")
			return
		}
		done <- e
	}()
	<-p.entered
	_, e := a.apiCalActivate(rfToolReq(`{"id":"` + c.ID + `","active":false}`))
	close(p.release)
	if e != nil {
		t.Fatal(e)
	}
	if e = <-done; e == nil || !strings.Contains(e.Error(), "calibration changed") {
		t.Fatal(e)
	}
}
