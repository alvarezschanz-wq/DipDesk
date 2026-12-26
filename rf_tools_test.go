package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/cmplx"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func rfToolReq(j string) *http.Request { return httptest.NewRequest("POST", "/", strings.NewReader(j)) }
func rfToolDemo(t *testing.T) *App {
	t.Helper()
	a := newApp(t.TempDir(), t.TempDir())
	if _, e := a.apiConnect(rfToolReq(`{"port":"demo-rf-toolbox"}`)); e != nil {
		t.Fatal(e)
	}
	a.sim.slow = false
	a.sim.noise = 0
	t.Cleanup(a.disconnect)
	return a
}
func rfToolCal(t *testing.T, a *App, name string, lo, hi float64, n int, thru bool) *Calibration {
	t.Helper()
	q := fmt.Sprintf(`{"name":%q,"lo":%.0f,"hi":%.0f,"points":%d,"avg":1,"thru":%t}`, name, lo, hi, n, thru)
	if _, e := a.apiCalBegin(rfToolReq(q)); e != nil {
		t.Fatal(e)
	}
	parts := []string{"open", "short", "load"}
	if thru {
		parts = append(parts, "load", "thru")
	}
	for i, p := range parts {
		a.sim.Attach(p)
		v, e := a.apiCalMeasure(rfToolReq("{}"))
		if e != nil {
			t.Fatal(p, e)
		}
		m := v.(map[string]any)
		if i == len(parts)-1 && m["done"] != true || i < len(parts)-1 && m["step"] != i+1 {
			t.Fatal(p, m)
		}
	}
	for _, c := range a.cals {
		if c.Name == name && a.rfCalActive[c.ID] {
			return c
		}
	}
	t.Fatal("calibration missing")
	return nil
}
func TestDD3CableAndCoax(t *testing.T) {
	a := rfToolDemo(t)
	a.sim.Attach("cable-open")
	if _, e := a.apiCable(rfToolReq("{}")); e == nil {
		t.Fatal("uncalibrated cable accepted")
	}
	hf := rfToolCal(t, a, "HF", hfLo, hfHi, 401, false)
	a.sim.Attach("cable-open")
	v, e := a.apiCable(rfToolReq("{}"))
	if e != nil {
		t.Fatal(e)
	}
	var data struct {
		Cable CableResult
		Table []struct {
			Name              string
			F, Loss, SampleHz float64
		}
		Cal string
	}
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(b, &data); e != nil {
		t.Fatal(e)
	}
	if data.Cal != "ok" || !rfCableOK(data.Cable) || data.Cable.Short {
		t.Fatal(data)
	}
	near(t, "50 ohm length", cMps*.66*data.Cable.Delay/2, 15.24, .02)
	for _, row := range data.Table {
		if row.F <= hfHi {
			if row.SampleHz == 0 {
				t.Fatal(row)
			}
			near(t, row.Name, row.Loss, .148*math.Sqrt(row.SampleHz/100e6)*15.24, .015)
		} else if row.Loss != -1 {
			t.Fatal("uncalibrated row", row)
		}
	}
	a.sim.Attach("load")
	v, e = a.apiCable(rfToolReq("{}"))
	if e != nil || !v.(map[string]any)["cable"].(CableResult).Loaded {
		t.Fatal("load", v, e)
	}
	a.sim.Attach("cable-short")
	v, e = a.apiCable(rfToolReq("{}"))
	if e != nil || !v.(map[string]any)["cable"].(CableResult).Short {
		t.Fatal("short", v, e)
	}
	rfToolCal(t, a, "VHF", vhfLo, vhfHi, 801, false)
	for _, k := range []struct {
		part     string
		z, l, vf float64
	}{{"cable", 50, 15.24, .66}, {"cable75", 75, 6.096, .85}} {
		a.sim.Attach(k.part + "-open")
		v, e = a.apiCoax(rfToolReq(`{"step":"open"}`))
		if e != nil {
			t.Fatal(k.part, e)
		}
		cr := v.(map[string]any)["cable"].(CableResult)
		near(t, k.part+" length", cMps*k.vf*cr.Delay/2, k.l, .2)
		a.sim.Attach(k.part + "-short")
		v, e = a.apiCoax(rfToolReq(`{"step":"short"}`))
		if e != nil {
			t.Fatal(k.part, e)
		}
		near(t, k.part+" Z0", v.(map[string]any)["z0"].(float64), k.z, 2)
	}
	a.sim.Attach("cable-open")
	if _, e = a.apiCoax(rfToolReq(`{"step":"open"}`)); e != nil {
		t.Fatal(e)
	}
	if _, e = a.apiCalActivate(rfToolReq(fmt.Sprintf(`{"id":%q,"active":false}`, hf.ID))); e != nil {
		t.Fatal(e)
	}
	a.sim.Attach("cable-short")
	if _, e = a.apiCoax(rfToolReq(`{"step":"short"}`)); e == nil {
		t.Fatal("stale OPEN accepted")
	}
	if _, e = a.apiCable(rfToolReq("{}")); e == nil {
		t.Fatal("inactive calibration accepted")
	}
}
func TestDD3CableAllRanges(t *testing.T) {
	a := rfToolDemo(t)
	for _, rg := range []struct {
		name   string
		lo, hi float64
		n      int
	}{
		{"HF", hfLo, hfHi, 401}, {"VHF", vhfLo, vhfHi, 801}, {"LoRa", loraLo, loraHi, 401}, {"23cm", shfLo, shfHi, 401},
	} {
		rfToolCal(t, a, rg.name, rg.lo, rg.hi, rg.n, false)
	}
	a.sim.Attach("cable-open")
	v, e := a.apiCable(rfToolReq("{}"))
	if e != nil {
		t.Fatal(e)
	}
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	var d struct {
		Table []struct {
			Name              string
			F, Loss, SampleHz float64
		}
	}
	if e = json.Unmarshal(b, &d); e != nil {
		t.Fatal(e)
	}
	if len(d.Table) != len(lossTable) {
		t.Fatal(len(d.Table))
	}
	for _, r := range d.Table {
		if r.SampleHz <= 0 || r.Loss < 0 {
			t.Fatal(r)
		}
		near(t, r.Name, r.Loss, .148*math.Sqrt(r.SampleHz/100e6)*15.24, .02)
	}
	// An open reading must not survive a reconnect, even if the record is later reactivated.
	if _, e = a.apiCoax(rfToolReq(`{"step":"open"}`)); e != nil {
		t.Fatal(e)
	}
	a.disconnect()
	if _, e = a.apiConnect(rfToolReq(`{"port":"demo-rf-toolbox"}`)); e != nil {
		t.Fatal(e)
	}
	a.sim.slow = false
	a.sim.noise = 0
	for _, c := range a.cals {
		if _, e = a.apiCalActivate(rfToolReq(fmt.Sprintf(`{"id":%q,"active":true}`, c.ID))); e != nil {
			t.Fatal(e)
		}
	}
	a.sim.Attach("cable-short")
	if _, e = a.apiCoax(rfToolReq(`{"step":"short"}`)); e == nil {
		t.Fatal("stale OPEN after reconnect")
	}
}

func TestDD3Choke(t *testing.T) {
	a := rfToolDemo(t)
	rfToolCal(t, a, "HF SOL", hfLo, hfHi, 401, false)
	if _, e := a.apiChoke(rfToolReq(`{"do":"measure"}`)); e == nil {
		t.Fatal("S21 without THRU")
	}
	hf := rfToolCal(t, a, "HF", hfLo, hfHi, 401, true)
	rfToolCal(t, a, "VHF", vhfLo, vhfHi, 801, true)
	ck := chokeDo(t, a, "open")
	if ck["groups"].([2]chokeGroup)[0].Cal != "HF" {
		t.Fatal(ck)
	}
	a.sim.Attach("none")
	rows := chokeDo(t, a, "measure")["rows"].([]chokeRow)
	for _, r := range rows {
		if !r.Limit || r.Bad {
			t.Fatal(r)
		}
	}
	if _, e := json.Marshal(rows); e != nil {
		t.Fatal(e)
	}
	a.sim.Attach("thru")
	rows = chokeDo(t, a, "measure")["rows"].([]chokeRow)
	for _, r := range rows {
		near(t, r.Name, r.DB, 0, .01)
	}
	chokeDo(t, a, "leads")
	a.sim.Attach("leads-joined")
	if v := chokeDo(t, a, "measure"); v["step"] != 2 {
		t.Fatal(v)
	}
	a.sim.Attach("leads-apart")
	if v := chokeDo(t, a, "measure"); v["done"] != true {
		t.Fatal(v)
	}
	a.sim.Attach("choke")
	rows = chokeDo(t, a, "measure")["rows"].([]chokeRow)
	for _, r := range rows {
		if r.Bad || r.Limit || r.State != 1 || r.Leads {
			t.Fatal(r)
		}
		near(t, r.Name, r.DB, chokeDB(chokeTrue(r.F)), .1)
		near(t, r.Name, r.Z/cmplx.Abs(chokeTrue(r.F)), 1, .02)
	}
	if _, e := a.apiCalActivate(rfToolReq(fmt.Sprintf(`{"id":%q,"active":false}`, hf.ID))); e != nil {
		t.Fatal(e)
	}
	if a.choke != nil {
		t.Fatal("stale lead state")
	}
}
func TestDD3TDR(t *testing.T) {
	a := rfToolDemo(t)
	c := rfToolCal(t, a, "TDR", 1.5e6, 200e6, 801, false)
	a.sim.Attach("cable-open")
	q := fmt.Sprintf(`{"id":%q,"vf":0.66}`, c.ID)
	v, e := a.apiRFTDR(rfToolReq(q))
	if e != nil {
		t.Fatal(e)
	}
	d := v.(map[string]any)["tdr"].(rfTDRResult)
	near(t, "TDR length", d.PeakDistance, 15.24, d.Resolution/2)
	near(t, "TDR resolution", d.Resolution, cMps*.66/(2*198.5e6), 1e-8)
	if d.MaxDistance <= 100 || d.MaxDistance >= 250 {
		t.Fatal(d.MaxDistance)
	}
	a.sim.Attach("load")
	v, e = a.apiRFTDR(rfToolReq(q))
	if e != nil {
		t.Fatal(e)
	}
	if peak := v.(map[string]any)["tdr"].(rfTDRResult).PeakDB; peak > -60 {
		t.Fatal("matched load peak", peak)
	}
	if _, e := a.apiCalActivate(rfToolReq(fmt.Sprintf(`{"id":%q,"active":false}`, c.ID))); e != nil {
		t.Fatal(e)
	}
	if _, e := a.apiRFTDR(rfToolReq(q)); e == nil {
		t.Fatal("inactive TDR calibration")
	}
}
func TestDD3TDRTwoReflections(t *testing.T) {
	f := make([]float64, 601)
	s := make([]complex128, len(f))
	const vf = .66
	for i := range f {
		f[i] = 1e6 + float64(i*300000+i%7)
		s[i] = cmplx.Rect(.6, -4*math.Pi*f[i]*12/(cMps*vf)) + cmplx.Rect(.3, -4*math.Pi*f[i]*37/(cMps*vf))
	}
	v, e := computeRFTDR(context.Background(), f, s, vf)
	if e != nil {
		t.Fatal(e)
	}
	near(t, "primary reflection", v.PeakDistance, 12, v.Resolution/2)
	peak := -160.0
	for i, d := range v.Distance {
		if math.Abs(d-37) < v.Resolution/2 {
			peak = math.Max(peak, v.DB[i])
		}
	}
	near(t, "secondary reflection", peak, 20*math.Log10(.3), .5)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = computeRFTDR(ctx, f, s, vf); e == nil {
		t.Fatal("canceled computation")
	}
}
