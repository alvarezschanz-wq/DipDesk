package main

import (
	"context"
	"math"
	"math/cmplx"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// Independent exact forward model; ideal measured zero is valid.
func rfFixture(f []float64, with21 bool) (*Calibration, error) {
	o, s, l, iso, thru := make([]complex128, len(f)), make([]complex128, len(f)), make([]complex128, len(f)), make([]complex128, len(f)), make([]complex128, len(f))
	for i := range f {
		ed, es, er := complex(.03, .02), complex(.12, -.08), complex(.6, .15)
		o[i], s[i], l[i] = ed+er/(1-es), ed-er/(1+es), ed
		iso[i], thru[i] = 0, complex(.4, -.3)
	}
	if !with21 {
		iso, thru = nil, nil
	}
	return computeRFCal(f, o, s, l, iso, thru)
}

func TestRFToolboxCalMath(t *testing.T) {
	f := []float64{4431000, 4431005, 4431011}
	c, err := rfFixture(f, true)
	if err != nil || !c.rfValid() {
		t.Fatalf("fixture: %v", err)
	}
	g, h := complex(.47, -.23), complex(.08, .06)
	raw11 := complex(.03, .02) + complex(.6, .15)*g/(1-complex(.12, -.08)*g)
	raw21 := complex(.4, -.3) * h
	a, b, err := c.rfApply([]float64{4431000, 4431008, 4431011}, []complex128{raw11, raw11, raw11}, []complex128{raw21, 0, raw21})
	if err != nil {
		t.Fatal(err)
	}
	for i := range a {
		if cmplx.Abs(a[i]-g) > 1e-12 {
			t.Fatal(a)
		}
	}
	if cmplx.Abs(b[0]-h) > 1e-12 || b[1] != 0 || cmplx.Abs(b[2]-h) > 1e-12 {
		t.Fatal(b)
	}
	if c.rfCovers([]float64{4430999}, false) || c.rfCovers([]float64{4431012}, false) {
		t.Fatal("extrapolation")
	}
	sol, err := rfFixture(f, false)
	if err != nil || !sol.rfCovers(f, false) || sol.rfCovers(f, true) {
		t.Fatal("SOL-only coverage")
	}
	// A correction singularity must fail atomically, not substitute a sample.
	c.Es[0] = [2]float64{1, 0}
	c.Er[0] = [2]float64{1, 0}
	c.Ed[0] = [2]float64{0, 0}
	input := []complex128{-1, raw11}
	a, b, err = c.rfApply(f[:2], input, nil)
	if err == nil || a != nil || b != nil || input[0] != -1 {
		t.Fatal("singular solve not rejected")
	}
}

func TestRFToolboxCalBoundariesAndInvalid(t *testing.T) {
	for _, edge := range rfCalEdges {
		f := []float64{edge - 20, edge - 10, edge + 10, edge + 20}
		c, err := rfFixture(f, true)
		if err != nil {
			t.Fatal(err)
		}
		if c.rfCovers([]float64{edge}, false) || c.rfCovers([]float64{edge + 1}, true) ||
			!c.rfCovers([]float64{edge - 15, edge - 10, edge + 10, edge + 15}, true) {
			t.Fatal("boundary interpolation", edge)
		}
		c, err = rfFixture([]float64{edge - 10, edge, edge + 10}, true)
		if err != nil || !c.rfCovers([]float64{edge}, true) || c.rfCovers([]float64{edge + 1}, true) {
			t.Fatal("exact boundary", edge, err)
		}
	}
	f := []float64{1e6, 1e6 + 1}
	one, zero := []complex128{1, 1}, []complex128{0, 0}
	if _, err := computeRFCal(f, one, one, zero, nil, nil); err == nil {
		t.Fatal("singular SOL accepted")
	}
	if _, err := computeRFCal(f, one, []complex128{-1, -1}, zero, one, one); err == nil {
		t.Fatal("bad THRU accepted")
	}
	if _, err := computeRFCal(f, []complex128{1, complex(math.NaN(), 0)}, one, zero, nil, nil); err == nil {
		t.Fatal("NaN accepted")
	}
	if _, err := rfFixture([]float64{1e6, 1e6}, false); err == nil {
		t.Fatal("invalid grid accepted")
	}
}

func TestRFToolboxCalWizard(t *testing.T) {
	root := t.TempDir()
	a := newApp(root, root)
	req := func(j string) *http.Request { return httptest.NewRequest("POST", "/", strings.NewReader(j)) }
	connect := func() {
		t.Helper()
		if _, err := a.apiConnect(req(`{"port":"demo-rf-toolbox"}`)); err != nil {
			t.Fatal(err)
		}
		a.sim.slow = false
		a.sim.noise = 0
	}
	connect()
	defer a.disconnect()
	begin := func(j string) {
		t.Helper()
		if _, err := a.apiCalBegin(req(j)); err != nil {
			t.Fatal(err)
		}
	}
	measure := func(part string, step int, done bool) {
		t.Helper()
		a.sim.Attach(part)
		v, err := a.apiCalMeasure(req(`{}`))
		if err != nil {
			t.Fatal(part, err)
		}
		r := v.(map[string]any)
		if done {
			if r["done"] != true {
				t.Fatal(part, r)
			}
		} else if r["step"] != step || r["warn"] != 0 {
			t.Fatal(part, r)
		}
	}
	begin(`{"name":"CW","lo":4431000,"hi":4433000,"points":401,"avg":2,"thru":true}`)
	measure("open", 1, false)
	// Wrong part cannot be accepted and must not increment step.
	a.sim.Attach("open")
	v, err := a.apiCalMeasure(req(`{}`))
	if err != nil || v.(map[string]any)["warn"] == 0 || a.cal.step != 1 {
		t.Fatal("wrong part", v, err)
	}
	if _, err = a.apiCalMeasure(req(`{"accept":true}`)); err == nil {
		t.Fatal("accepted wrong standard")
	}
	measure("short", 2, false)
	measure("load", 3, false)
	measure("load", 4, false) // independently acquired isolation
	a.sim.Attach("load")
	if _, err = a.apiCalMeasure(req(`{}`)); err == nil || a.cal.step != 4 || len(a.cals) != 0 {
		t.Fatal("invalid THRU saved", err)
	}
	measure("thru", 5, true)
	if len(a.cals) != 1 || !a.rfCalActive[a.cals[0].ID] || !a.cals[0].HasThru {
		t.Fatal("missing saved calibration")
	}
	id := a.cals[0].ID
	a.sim.Attach("atten20")
	sweep := func(lo, hi float64, n int, w21 bool, kind string) {
		t.Helper()
		f, x, y, u, err := a.sweepGrid(context.Background(), lo, hi, n, 1, w21, lo, hi)
		if err != nil || u.Kind != kind || len(f) != n {
			t.Fatalf("sweep %v %v %v", u, err, len(f))
		}
		if kind == "ok" {
			for i := range x {
				if cmplx.Abs(x[i]) > 2e-6 || (w21 && cmplx.Abs(y[i]-.1) > 2e-6) {
					t.Fatal("attenuator", i, x[i], y)
				}
			}
		}
	}
	sweep(4431000, 4433000, 401, true, "ok")
	sweep(4431000, 4433000, 201, true, "ok")
	sweep(4431000, 4433000, 801, true, "ok")
	sweep(4430999, 4433000, 401, true, "none")
	// Frequency vector really saved, same as the acquired 401-point grid.
	f, _, _, err := a.dev.ScanGrid(context.Background(), 4431000, 4433000, 401, 1, true, true, nil)
	if err != nil || !slices.Equal(f, a.cals[0].Freq) {
		t.Fatal("stored grid")
	}
	f, x, _, u, err := a.sweepGrid(context.Background(), 4432000, 4432000, 21, 1, false, 4432000, 4432000)
	if err != nil || len(f) != 1 || cmplx.Abs(x[0]) > 2e-6 || u.Kind != "ok" {
		t.Fatal("tune", u, err)
	}
	a.disconnect()
	connect()
	a.sim.Attach("atten20")
	if len(a.cals) != 1 || a.rfCalActive[id] {
		t.Fatal("automatic reuse")
	}
	sweep(4431000, 4433000, 401, true, "none")
	if _, err = a.apiCalActivate(req(`{"id":"` + id + `","active":true}`)); err != nil {
		t.Fatal(err)
	}
	sweep(4431000, 4433000, 401, true, "ok")
	if _, err = a.apiCalActivate(req(`{"id":"` + id + `","active":false}`)); err != nil {
		t.Fatal(err)
	}
	sweep(4431000, 4433000, 401, true, "none")
	// SOL-only calibration cannot accidentally mark S21 calibrated.
	begin(`{"name":"SOL","lo":4431000,"hi":4433000,"points":201,"thru":false}`)
	measure("open", 1, false)
	measure("short", 2, false)
	measure("load", 3, true)
	a.sim.Attach("atten20")
	sweep(4431000, 4433000, 201, false, "ok")
	sweep(4431000, 4433000, 201, true, "none")
	// Other profiles never load these records.
	a.disconnect()
	if _, err = a.apiConnect(req(`{"port":"demo"}`)); err != nil {
		t.Fatal(err)
	}
	if len(a.cals) != 0 {
		t.Fatal("F1 calibration leaked into H4")
	}
}

func TestRFToolboxCalStore(t *testing.T) {
	s := &Store{root: t.TempDir(), rfToolbox: true}
	c, err := rfFixture([]float64{1e6, 1e6 + 1}, true)
	if err != nil {
		t.Fatal(err)
	}
	c.Name = "same"
	if err = s.SaveRFCal(c); err != nil {
		t.Fatal(err)
	}
	first := c.ID
	if err = s.SaveRFCal(c); err != nil {
		t.Fatal(err)
	}
	if first == c.ID || len(s.Cals()) != 2 {
		t.Fatal("older record destroyed")
	}
	c.Er[1] = [2]float64{}
	if err = s.SaveRFCal(c); err == nil || len(s.Cals()) != 2 {
		t.Fatal("invalid record saved")
	}
	s.rfToolbox = false
	if len(s.Cals()) != 0 {
		t.Fatal("wrong profile")
	}
}
