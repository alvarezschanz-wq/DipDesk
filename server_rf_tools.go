package main

import (
	"context"
	"math"
	"math/cmplx"
	"net/http"
	"slices"
	"sort"
)

// DD3 never falls back to uncorrected data. A plan binds a measurement to one
// connection, activation epoch, and the recorded calibration grid.
type rfToolPlan struct {
	dev        *Device
	cal        *Calibration
	epoch      uint64
	start, end int
}
type rfToolSweep struct {
	plan   rfToolPlan
	f      []float64
	s      []complex128
	result CableResult
}
type rfCoaxSession struct{ sweep rfToolSweep }

func (a *App) invalidateRFTools() {
	a.rfToolEpoch++
	a.rfCoax = nil
	a.choke = nil
}
func (a *App) rfPlanCurrent(p rfToolPlan) bool {
	return p.cal != nil && a.dev != nil && a.dev == p.dev && a.file == nil && a.cal == nil && a.rfToolEpoch == p.epoch && a.rfCalActive[p.cal.ID]
}

// With a.mu held. Reuse the original acquisition, not a nominal uniform grid.
func (a *App) rfPlanRange(lo, hi float64, id string) (rfToolPlan, error) {
	var best rfToolPlan
	if a.dev == nil || !a.dev.rfToolbox || a.file != nil || a.cal != nil {
		return best, userError("Connect the RF Toolbox F1 and finish or cancel calibration first.")
	}
	for _, c := range a.cals {
		if !a.rfCalActive[c.ID] || !c.rfValid() || id != "" && c.ID != id || c.Lo > lo || c.Hi < hi {
			continue
		}
		i, j := sort.SearchFloat64s(c.Freq, lo), sort.Search(len(c.Freq), func(i int) bool { return c.Freq[i] > hi })
		if j-i < 32 {
			continue
		}
		if best.cal == nil || c.Hi-c.Lo < best.cal.Hi-best.cal.Lo || c.Hi-c.Lo == best.cal.Hi-best.cal.Lo && (c.Points > best.cal.Points || c.Points == best.cal.Points && c.ID > best.cal.ID) {
			best = rfToolPlan{a.dev, c, a.rfToolEpoch, i, j}
		}
	}
	if best.cal == nil {
		return best, userError("Activate a matching F1 calibration with at least 32 points in this range.")
	}
	return best, nil
}
func (a *App) rfAcquire(ctx context.Context, p rfToolPlan) (rfToolSweep, error) {
	var out rfToolSweep
	a.mu.Lock()
	ok := a.rfPlanCurrent(p)
	a.mu.Unlock()
	if !ok {
		return out, userError("Connection or calibration changed; start the measurement again.")
	}
	f, s, _, err := p.dev.ScanGrid(ctx, p.cal.Lo, p.cal.Hi, p.cal.Points, 1, true, false, a.progressFor(p.dev))
	if err != nil {
		if p.dev.Dead() != nil {
			a.dropDead(p.dev)
		}
		return out, err
	}
	if !slices.Equal(f, p.cal.Freq) {
		return out, userError("F1 sweep grid changed; recalibrate.")
	}
	s, _, err = p.cal.rfApply(f, s, nil)
	if err != nil {
		return out, err
	}
	a.mu.Lock()
	ok = a.rfPlanCurrent(p)
	a.mu.Unlock()
	if !ok || ctx.Err() != nil {
		return out, userError("Connection or calibration changed; start the measurement again.")
	}
	f, s = f[p.start:p.end], s[p.start:p.end]
	return rfToolSweep{p, f, s, analyzeCable(f[0], f[len(f)-1], s, f)}, nil
}
func rfMaxStep(f []float64) float64 {
	var d float64
	for i := 1; i < len(f); i++ {
		d = math.Max(d, f[i]-f[i-1])
	}
	return d
}
func (s rfToolSweep) meta() map[string]any {
	return map[string]any{"id": s.plan.cal.ID, "name": s.plan.cal.Name, "lo": s.f[0], "hi": s.f[len(s.f)-1], "points": len(s.f), "maxStepHz": rfMaxStep(s.f)}
}
func rfCableOK(c CableResult) bool   { return c.Valid && !c.Loaded && !c.Alias }
func rfDelayAgree(a, b float64) bool { return math.Abs(a-b) <= math.Max(5e-9, .15*math.Max(a, b)) }
func (a *App) rfCableSweeps(ctx context.Context, all bool) ([]rfToolSweep, error) {
	ranges := [][2]float64{{hfLo, hfHi}, {vhfLo, vhfHi}, {loraLo, loraHi}, {shfLo, shfHi}}
	if !all {
		ranges = ranges[:2]
	}
	a.mu.Lock()
	plans := make([]rfToolPlan, len(ranges))
	for i, r := range ranges {
		p, e := a.rfPlanRange(r[0], r[1], "")
		if i == 0 && e != nil {
			a.mu.Unlock()
			return nil, userError("Activate HF all bands SOL (1.5–31 MHz, at least 32 points) first.")
		}
		plans[i] = p
	}
	a.mu.Unlock()
	out := make([]rfToolSweep, len(plans))
	for i, p := range plans {
		if p.cal == nil {
			continue
		}
		if !all && i == 1 && (!rfCableOK(out[0].result) || cMps*.66*out[0].result.Delay/2 >= 10) {
			continue
		}
		s, e := a.rfAcquire(ctx, p)
		if e != nil {
			return nil, e
		}
		out[i] = s
	}
	a.mu.Lock()
	ok := a.rfPlanCurrent(plans[0])
	a.mu.Unlock()
	if !ok {
		return nil, userError("Calibration changed; measure again.")
	}
	return out, nil
}
func rfBestCable(s []rfToolSweep, limit float64) rfToolSweep {
	h := s[0]
	v := s[1]
	if v.plan.cal != nil && rfCableOK(h.result) && rfCableOK(v.result) && h.result.Short == v.result.Short && cMps*.66*h.result.Delay/2 < limit && rfDelayAgree(h.result.Delay, v.result.Delay) {
		return v
	}
	return h
}
func (a *App) apiRFCable(r *http.Request) (any, error) {
	if !a.rfToolJob.TryLock() {
		return nil, userError("Another RF tool is measuring.")
	}
	defer a.rfToolJob.Unlock()
	sw, e := a.rfCableSweeps(r.Context(), true)
	if e != nil {
		return nil, e
	}
	best := rfBestCable(sw, 15)
	type loss struct {
		Name     string  `json:"name"`
		F        float64 `json:"f"`
		Loss     float64 `json:"loss"`
		Rough    bool    `json:"rough"`
		SampleHz float64 `json:"sampleHz,omitempty"`
	}
	rows := []loss{}
	for _, b := range lossTable {
		row := loss{Name: b.Name, F: b.F, Loss: -1}
		for _, s := range sw {
			// A long cable may attenuate a genuine far-end reflection below
			// the generic "loaded" amplitude threshold at higher bands. Only
			// accept those loss points if the HF open/short was established
			// and the higher-band phase still agrees with its delay.
			h := sw[0].result
			if s.plan.cal == nil || !rfCableOK(h) || !s.result.Valid || s.result.Alias ||
				!rfDelayAgree(h.Delay, s.result.Delay) || h.Short != s.result.Short ||
				b.F < s.f[0] || b.F > s.f[len(s.f)-1] {
				continue
			}
			i := sort.SearchFloat64s(s.f, b.F)
			if i > 0 && (i == len(s.f) || b.F-s.f[i-1] < s.f[i]-b.F) {
				i--
			}
			m := cmplx.Abs(s.s[i])
			if m >= 1e-4 && m <= 1.02 {
				row.Loss = -10 * math.Log10(math.Min(1, m))
				row.SampleHz = s.f[i]
			}
			break
		}
		rows = append(rows, row)
	}
	return map[string]any{"cable": best.result, "table": rows, "cal": "ok", "rough": false, "rf": best.meta()}, nil
}
func (a *App) apiRFCoax(r *http.Request) (any, error) {
	if !a.rfToolJob.TryLock() {
		return nil, userError("Another RF tool is measuring.")
	}
	defer a.rfToolJob.Unlock()
	q, e := body[struct{ Step string }](r)
	if e != nil {
		return nil, e
	}
	switch q.Step {
	case "open":
		a.mu.Lock()
		a.rfCoax = nil
		a.mu.Unlock()
		sw, e := a.rfCableSweeps(r.Context(), false)
		if e != nil {
			return nil, e
		}
		s := rfBestCable(sw, 10)
		if !rfCableOK(s.result) || s.result.Short {
			return nil, userError("No reliable open-ended cable reading. Check the cable, calibration and sweep spacing.")
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if !a.rfPlanCurrent(s.plan) {
			return nil, userError("Calibration changed; measure OPEN again.")
		}
		a.rfCoax = &rfCoaxSession{s}
		return map[string]any{"cable": s.result, "cal": "ok", "rf": s.meta()}, nil
	case "short":
		a.mu.Lock()
		open := a.rfCoax
		a.mu.Unlock()
		if open == nil {
			return nil, userError("Measure OPEN again (connection or calibration may have changed).")
		}
		s, e := a.rfAcquire(r.Context(), open.sweep.plan)
		if e != nil {
			return nil, e
		}
		if !rfCableOK(s.result) || !s.result.Short || !rfDelayAgree(open.sweep.result.Delay, s.result.Delay) {
			return nil, userError("SHORT does not agree with OPEN. Check the same cable and termination.")
		}
		z := coaxZ0(open.sweep.s, s.s)
		if z <= 0 || math.IsNaN(z) || math.IsInf(z, 0) {
			return nil, userError("Cannot resolve characteristic impedance on this sweep.")
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.rfCoax != open || !a.rfPlanCurrent(s.plan) {
			return nil, userError("OPEN changed; measure it again.")
		}
		a.rfCoax = nil
		return map[string]any{"z0": z, "cal": "ok", "rf": s.meta()}, nil
	default:
		return nil, userError("Choose OPEN or SHORT.")
	}
}
