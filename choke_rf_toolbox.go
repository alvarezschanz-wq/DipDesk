package main

import (
	"math"
	"math/cmplx"
	"net/http"
)

// Use a single active forward calibration per band group. Tune measures the
// exact band centre, with DD2 interpolation only inside calibrated coverage.
func (a *App) rfChokeCal(rows []chokeRow, k int) *Calibration {
	var f []float64
	for _, row := range rows {
		if row.Group == k {
			f = append(f, row.F)
		}
	}
	return a.pickRFCal(f, true)
}
func (a *App) rfChokeRead(r *http.Request, p rfToolPlan, hz float64) (complex128, complex128, error) {
	a.mu.Lock()
	ok := a.rfPlanCurrent(p)
	a.mu.Unlock()
	if !ok {
		return 0, 0, userError("Calibration changed; reopen Choke Check.")
	}
	f, x, y, e := p.dev.ScanGrid(r.Context(), hz, hz, 2, 1, true, true, nil)
	if e != nil {
		if p.dev.Dead() != nil {
			a.dropDead(p.dev)
		}
		return 0, 0, e
	}
	if len(f) != 1 || f[0] != hz || len(y) != 1 {
		return 0, 0, userError("Unexpected F1 choke sample.")
	}
	x, y, e = p.cal.rfApply(f, x, y)
	if e != nil {
		return 0, 0, e
	}
	a.mu.Lock()
	ok = a.rfPlanCurrent(p)
	a.mu.Unlock()
	if !ok || r.Context().Err() != nil {
		return 0, 0, userError("Connection or calibration changed; reopen Choke Check.")
	}
	return x[0], y[0], nil
}

// Equivalent to chokeZ, but avoid division by zero at the THRU and at the
// isolation floor. A numerical or fixture limit is not an impedance reading.
func rfChokeResult(rr *chokeRow, s complex128, j [3]complex128, fixtureBad bool) {
	rr.State, rr.DB, rr.R, rr.X, rr.Z, rr.Bad, rr.Limit = 1, 0, 0, 0, 0, fixtureBad, false
	if fixtureBad || cmplx.Abs(j[0]) < .05 || bad(j[0]) {
		rr.Bad = true
		return
	}
	x, o := s/j[0], j[2]/j[0]
	if bad(x) || bad(o) || cmplx.Abs(1-j[1]) < 1e-6 || cmplx.Abs(1-o) < 1e-6 {
		rr.Bad = true
		return
	}
	if cmplx.Abs(x-o) < .001 {
		rr.Limit = true
		rr.DB = -60
		return
	}
	z := 100 * (1 - x) * (1 - o) / ((x - o) * (1 - j[1]))
	if bad(z) || cmplx.Abs(100+z) < 1e-6 {
		rr.Bad = true
		return
	}
	db := chokeDB(z)
	if math.IsNaN(db) || math.IsInf(db, 0) {
		rr.Bad = true
		return
	}
	if db <= -60 {
		rr.Limit = true
		rr.DB = -60
		return
	}
	rr.DB, rr.R, rr.X, rr.Z = db, real(z), imag(z), cmplx.Abs(z)
	rr.Bad = rr.R < -5 && rr.R < -.2*math.Abs(rr.X)
}
