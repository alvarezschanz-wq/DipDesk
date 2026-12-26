package main

import (
	"context"
	"math"
	"math/cmplx"
	"net/http"
	"time"
)

type rfTDRResult struct {
	Distance     []float64 `json:"distance"`
	DB           []float64 `json:"db"`
	PeakDistance float64   `json:"peakDistance"`
	PeakDB       float64   `json:"peakDb"`
	Resolution   float64   `json:"resolution"`
	MaxDistance  float64   `json:"maxDistance"`
	VF           float64   `json:"vf"`
}

// Bandpass impulse magnitude from calibrated complex reflection. Hann taper
// and trapezoidal quadrature use the real (possibly segmented) frequency grid.
// No DC extrapolation, impedance step response or invented negative frequencies.
func computeRFTDR(ctx context.Context, f []float64, s []complex128, vf float64) (rfTDRResult, error) {
	var out rfTDRResult
	if !validRFCalGrid(f) || len(f) < 32 || !rfFinite(s, len(f)) || !(vf >= .3 && vf <= 1) {
		return out, userError("TDR needs at least 32 calibrated samples and a valid velocity factor.")
	}
	n := len(f)
	span := f[n-1] - f[0]
	delta := rfMaxStep(f)
	bins := max(257, 2*n+1)
	maxT := 1 / (2 * delta)
	out = rfTDRResult{Distance: make([]float64, bins), DB: make([]float64, bins), Resolution: cMps * vf / (2 * span), MaxDistance: cMps * vf * maxT / 2, VF: vf, PeakDB: -161}
	sum := make([]complex128, bins)
	var norm float64
	for i, hz := range f {
		if i%16 == 0 && ctx.Err() != nil {
			return rfTDRResult{}, ctx.Err()
		}
		left, right := max(0, i-1), min(n-1, i+1)
		w := (f[right] - f[left]) / 2 * (.5 - .5*math.Cos(2*math.Pi*(hz-f[0])/span))
		norm += w
		v := s[i] * complex(w, 0)
		step := cmplx.Rect(1, 2*math.Pi*(hz-f[0])*maxT/float64(bins-1))
		for j := range sum {
			sum[j] += v
			v *= step
		}
	}
	for i, v := range sum {
		d := out.MaxDistance * float64(i) / float64(bins-1)
		db := 20 * math.Log10(math.Max(1e-8, cmplx.Abs(v)/norm))
		out.Distance[i], out.DB[i] = d, db
		if db > out.PeakDB {
			out.PeakDistance, out.PeakDB = d, db
		}
	}
	return out, nil
}
func (a *App) apiRFTDR(r *http.Request) (any, error) {
	if !a.rfToolJob.TryLock() {
		return nil, userError("Another RF tool is measuring.")
	}
	defer a.rfToolJob.Unlock()
	q, e := body[struct {
		ID string
		VF float64
	}](r)
	if e != nil {
		return nil, e
	}
	if !(q.VF >= .3 && q.VF <= 1) {
		return nil, userError("Use a velocity factor from 0.30 to 1.00.")
	}
	a.mu.Lock()
	var p rfToolPlan
	for _, c := range a.cals {
		if q.ID != "" && c.ID == q.ID {
			p, e = a.rfPlanRange(c.Lo, c.Hi, c.ID)
			break
		}
	}
	a.mu.Unlock()
	if e != nil {
		return nil, e
	}
	if p.cal == nil {
		return nil, userError("Choose an active F1 SOL calibration with at least 32 points.")
	}
	s, e := a.rfAcquire(r.Context(), p)
	if e != nil {
		return nil, e
	}
	t, e := computeRFTDR(r.Context(), s.f, s.s, q.VF)
	if e != nil {
		return nil, e
	}
	a.mu.Lock()
	ok := a.rfPlanCurrent(p)
	a.mu.Unlock()
	if !ok {
		return nil, userError("Calibration changed; measure again.")
	}
	return map[string]any{"tdr": t, "rf": s.meta(), "cal": "ok", "at": time.Now().Format("2006-01-02 15:04:05")}, nil
}
