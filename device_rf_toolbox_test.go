package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// Force fragmented reads, including the prompt split across several reads.
type rfFragmentPort struct{ Port }

func (p rfFragmentPort) Read(b []byte) (int, error) { return p.Port.Read(b[:min(len(b), 3)]) }

func TestRFToolboxConnect(t *testing.T) {
	s := newSimRFToolbox(false)
	s.calOn = true // must be explicitly switched to RAW
	d, err := openDevice(rfFragmentPort{s}, "SIM-RF")
	if err != nil {
		t.Fatal(err)
	}
	if !d.rfToolbox || d.MaxPoints != 201 || d.Version != "0.3.0" || d.DevCal || d.binary || s.calOn || d.Battery() != -1 {
		t.Fatalf("incorrect RF Toolbox profile: %+v", d)
	}
	d.Close()
	want := "version,info,help,ping,cal off,cal"
	if strings.Join(s.log, ",") != want {
		t.Fatalf("unexpected commands: %v", s.log)
	}
	if !s.closed {
		t.Fatal("port still open")
	}
}

func TestRFToolboxSegmented(t *testing.T) {
	s := newSimRFToolbox(false)
	s.noise = 0
	s.Attach("bandpass")
	d, err := openDevice(s, "SIM-RF")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for _, n := range []int{2, 101, 201, 202, 401, 801, 6401} {
		// Include non-integral nominal steps, to exercise integer grid handling.
		lo, hi := float64(4431001), float64(4933037)
		f, a, b, err := d.ScanGrid(context.Background(), lo, hi, n, 2, true, true, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(f) != n || len(a) != n || len(b) != n || f[0] != lo || f[n-1] != hi {
			t.Fatalf("invalid sweep n=%d; lengths %d %d %d", n, len(f), len(a), len(b))
		}
		for i, hz := range f {
			if i > 0 && hz <= f[i-1] || math.Abs(hz-freqAt(lo, hi, n, i)) > 2 {
				t.Fatalf("invalid frequency %d: %.0f", i, hz)
			}
			if bad(a[i]) || bad(b[i]) {
				t.Fatal("bad sample")
			}
		}
	}
	for _, l := range s.log {
		if strings.HasPrefix(l, "scan ") {
			var lo, hi int64
			var n, mask int
			if _, err := fmt.Sscanf(l, "scan %d %d %d %d", &lo, &hi, &n, &mask); err != nil || mask != 7 || n < 2 || n > 201 {
				t.Fatalf("invalid command %q", l)
			}
		}
	}
}

func TestRFToolboxTuneAndLimits(t *testing.T) {
	s := newSimRFToolbox(false)
	d, err := openDevice(s, "SIM-RF")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for _, hz := range []float64{50000, 4432000, 1300000000} {
		f, a, b, err := d.ScanGrid(context.Background(), hz, hz, 21, 1, true, false, nil)
		if err != nil || len(f) != 1 || f[0] != hz || len(a) != 1 || b != nil {
			t.Fatalf("tune %.0f: %v %v", hz, f, err)
		}
	}
	if s.log[len(s.log)-1] != "scan 1299999999 1300000000 2 3" {
		t.Fatal(s.log)
	}
	count := len(s.log)
	for _, q := range []struct {
		lo, hi float64
		n      int
	}{
		{49999, 100000, 101}, {1299999999, 1300000001, 2}, {4431000, 4431005, 101}, {2e6, 1e6, 101},
	} {
		f, a, b, err := d.ScanGrid(context.Background(), q.lo, q.hi, q.n, 1, true, true, nil)
		if err == nil || f != nil || a != nil || b != nil {
			t.Fatalf("accepted invalid sweep: %+v", q)
		}
	}
	if len(s.log) != count {
		t.Fatal("invalid request reached device")
	}
}

func TestRFToolboxReplyValidation(t *testing.T) {
	good := "1000000 0 0 0 0\r\n1000001 0.1 -0.2 0.3 -0.4"
	f, a, b, err := parseRFToolboxScan(good, 1000000, 1000001, 2, true)
	if err != nil || f[1] != 1000001 || a[0] != 0 || b[0] != 0 || a[1] != complex(.1, -.2) || b[1] != complex(.3, -.4) {
		t.Fatalf("%v %v %v %v", f, a, b, err)
	}
	for _, txt := range []string{
		"ERR: RF or calibration error; scan discarded",
		"1000000 1 0 1 0",
		strings.Replace(good, "1000001", "1000002", 1),
		strings.Replace(good, "1000001", "1000000", 1),
		strings.Replace(good, "0.1", "NaN", 1),
		strings.Replace(good, "0.1", "Inf", 1),
		strings.Replace(good, "0.1", "1e100", 1),
		good + "\n1000002 1 0 1 0",
		strings.Replace(good, "0.3 -0.4", "0.3", 1),
	} {
		f, a, b, err := parseRFToolboxScan(txt, 1000000, 1000001, 2, true)
		if err == nil || f != nil || a != nil || b != nil {
			t.Fatalf("invalid response accepted: %q", txt)
		}
	}
}

func TestRFToolboxCancelAndReconnect(t *testing.T) {
	s := newSimRFToolbox(false)
	d, err := openDevice(s, "SIM-RF")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	f, a, b, err := d.ScanGrid(ctx, 1e6, 2e6, 401, 1, true, true, func(float64) { cancel() })
	if !errors.Is(err, context.Canceled) || f != nil || a != nil || b != nil {
		t.Fatalf("partial canceled sweep: %v", err)
	}
	if len(s.log) != 7 {
		t.Fatalf("unexpected additional scans %v", s.log)
	}
	// A canceled request that finished its first segment has a clean prompt.
	f, _, _, err = d.ScanGrid(context.Background(), 1e6, 2e6, 101, 1, true, false, nil)
	if err != nil || len(f) != 101 {
		t.Fatalf("rescan: %v", err)
	}
	d.Close()
	d, err = openDevice(newSimRFToolbox(false), "SIM-RF2")
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
}

func TestRFToolboxAPI(t *testing.T) {
	root := t.TempDir()
	a := newApp(root, root)
	req := func(json string) *http.Request { return httptest.NewRequest("POST", "/", strings.NewReader(json)) }
	if _, err := a.apiConnect(req(`{"port":"demo-rf-toolbox"}`)); err != nil {
		t.Fatal(err)
	}
	defer a.disconnect()
	// Accelerate the fixture for tests, after establishing the real connection.
	a.sim.slow = false
	state, err := a.apiState(nil)
	if err != nil {
		t.Fatal(err)
	}
	info := state.(map[string]any)
	dev := info["device"].(map[string]any)
	if dev["profile"] != rfToolboxProfile || dev["rawOnly"] != true || info["dataDir"] != filepath.Join(root, "demo", "rf-toolbox-f1") {
		t.Fatal(info)
	}
	if _, err := a.apiCalBegin(req(`{"lo":4431000,"hi":4433000,"name":"CW","thru":true}`)); err == nil {
		t.Fatal("DD1 must not claim calibrated data")
	}
	// Make sure any stale calibrations cannot be applied by the API.
	a.cals = []*Calibration{{Lo: 1e6, Hi: 2e6, HasThru: true}}
	v, err := a.apiSweep(req(`{"f0":1000001,"f1":1002004,"points":201,"s21":true}`))
	if err != nil {
		t.Fatal(err)
	}
	out := v.(map[string]any)
	freq := out["freq"].([]float64)
	if len(freq) != 201 || out["cal"].(usedCal).Kind != "none" {
		t.Fatal(out)
	}
	if freq[1] != 1000011 || freq[len(freq)-1] != 1002004 {
		t.Fatal(freq)
	}
	tune, err := a.apiSweep(req(`{"f0":4432000,"f1":4432000,"points":21}`))
	if err != nil || len(tune.(map[string]any)["freq"].([]float64)) != 1 {
		t.Fatalf("tune: %v", err)
	}
	wide, err := a.apiWide(req(`{"f0":1000000,"f1":2000001,"points":401}`))
	if err != nil || len(wide.(map[string]any)["freq"].([]float64)) != 401 {
		t.Fatalf("wide: %v", err)
	}
	touch := touchstone(freq[0], freq[len(freq)-1], unpack(out["s11"].([][2]float64)), unpack(out["s21"].([][2]float64)), "RAW", freq)
	if !strings.Contains(touch, "1000011 ") {
		t.Fatal("exact grid not exported")
	}
	if !validExportGrid(freq, freq[0], freq[len(freq)-1], 201) || validExportGrid([]float64{1, 1}, 1, 1, 2) {
		t.Fatal("export grid validation")
	}
}

// Lose the link after a scan command was sent, before the final prompt.
type rfBrokenPort struct {
	Port
	failRead bool
	scans    int
}

func (p *rfBrokenPort) Write(b []byte) (int, error) {
	if strings.HasPrefix(string(b), "scan ") {
		p.scans++
		p.failRead = true
	}
	return p.Port.Write(b)
}
func (p *rfBrokenPort) Read(b []byte) (int, error) {
	if p.failRead {
		return 0, errors.New("simulated USB detach")
	}
	return p.Port.Read(b)
}
func TestRFToolboxDetach(t *testing.T) {
	p := &rfBrokenPort{Port: newSimRFToolbox(false)}
	d, err := openDevice(p, "SIM")
	if err != nil {
		t.Fatal(err)
	}
	f, a, b, err := d.ScanGrid(context.Background(), 1e6, 2e6, 401, 1, true, true, nil)
	if err == nil || f != nil || a != nil || b != nil || d.Dead() == nil {
		t.Fatal("detach did not invalidate acquisition")
	}
	if _, _, _, err = d.ScanGrid(context.Background(), 1e6, 2e6, 101, 1, true, true, nil); err == nil || p.scans != 1 {
		t.Fatal("sent a new scan to a broken link")
	}
	d.Close()
}
