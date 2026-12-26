package main

// F1 PC-side calibration, matching the RF Toolbox forward tracking model.
// Keep the measured integer-Hz grid; never extrapolate or interpolate over a
// harmonic transition. No synthetic replacement of invalid error terms.
import (
	"fmt"
	"math"
	"math/cmplx"
	"sort"
)

const rfCalProfile = "dipstick-rf-toolbox-f1-raw-sol-iso-thru-v1"
const rfCalEpsilon = 1e-9

var rfCalEdges = []float64{270e6, 540e6, 810e6}

func validRFCalGrid(f []float64) bool {
	if len(f) < 2 || len(f) > 6401 {
		return false
	}
	for i, x := range f {
		if math.IsNaN(x) || math.IsInf(x, 0) || x != math.Trunc(x) ||
			x < rfToolboxMinHz || x > rfToolboxMaxHz || (i > 0 && x <= f[i-1]) {
			return false
		}
	}
	return true
}

func rfFinite(v []complex128, n int) bool {
	if len(v) != n {
		return false
	}
	for _, z := range v {
		if bad(z) {
			return false
		}
	}
	return true
}

func computeRFCal(f []float64, open, short, load, iso, thru []complex128) (*Calibration, error) {
	n := len(f)
	if !validRFCalGrid(f) || !rfFinite(open, n) || !rfFinite(short, n) || !rfFinite(load, n) ||
		((iso != nil || thru != nil) && (!rfFinite(iso, n) || !rfFinite(thru, n))) {
		return nil, fmt.Errorf("invalid F1 calibration data or frequency grid")
	}
	es, er := make([]complex128, n), make([]complex128, n)
	for i := range f {
		o, s := open[i]-load[i], short[i]-load[i]
		if cmplx.Abs(o-s) < rfCalEpsilon {
			return nil, fmt.Errorf("OPEN/SHORT indistinguishable at %.0f Hz; redo calibration", f[i])
		}
		es[i], er[i] = (o+s)/(o-s), -2*o*s/(o-s)
		if bad(es[i]) || bad(er[i]) || cmplx.Abs(er[i]) < rfCalEpsilon {
			return nil, fmt.Errorf("invalid SOL terms at %.0f Hz; redo calibration", f[i])
		}
	}
	c := &Calibration{Profile: rfCalProfile, Freq: append([]float64(nil), f...), Lo: f[0], Hi: f[n-1], Points: n, Ed: pack(load), Es: pack(es), Er: pack(er)}
	if thru != nil {
		et := make([]complex128, n)
		for i := range f {
			et[i] = thru[i] - iso[i]
			if bad(et[i]) || cmplx.Abs(et[i]) < 1e-4 || cmplx.Abs(thru[i]) < 5*cmplx.Abs(iso[i]) {
				return nil, fmt.Errorf("weak THRU relative to ISOLATION at %.0f Hz; check both ports", f[i])
			}
		}
		c.HasThru, c.Ex, c.Et = true, pack(iso), pack(et)
	}
	return c, nil
}

func (c *Calibration) rfValid() bool {
	if c.Profile != rfCalProfile || !validRFCalGrid(c.Freq) || c.Points != len(c.Freq) ||
		c.Lo != c.Freq[0] || c.Hi != c.Freq[c.Points-1] {
		return false
	}
	valid := func(v [][2]float64, nonzero bool) bool {
		if len(v) != c.Points {
			return false
		}
		for _, p := range v {
			z := complex(p[0], p[1])
			if bad(z) || (nonzero && cmplx.Abs(z) < rfCalEpsilon) {
				return false
			}
		}
		return true
	}
	return valid(c.Ed, false) && valid(c.Es, false) && valid(c.Er, true) &&
		(!c.HasThru || valid(c.Ex, false) && valid(c.Et, true))
}

func rfCalBand(f float64) int {
	for i, edge := range rfCalEdges {
		if f <= edge {
			return i
		}
	}
	return len(rfCalEdges)
}

// The validity of c has already been checked. Exact samples, including
// transition frequencies, are always preferred.
func (c *Calibration) rfAt(f float64) (terms, bool) {
	j := sort.SearchFloat64s(c.Freq, f)
	if j == len(c.Freq) || math.IsNaN(f) {
		return terms{}, false
	}
	i, k := j, 0.0
	if c.Freq[j] != f {
		if j == 0 || rfCalBand(c.Freq[j-1]) != rfCalBand(c.Freq[j]) {
			return terms{}, false
		}
		i = j - 1
		k = (f - c.Freq[i]) / (c.Freq[j] - c.Freq[i])
	}
	v := func(p [][2]float64) complex128 {
		a, b := p[i], p[j]
		return complex(a[0]+k*(b[0]-a[0]), a[1]+k*(b[1]-a[1]))
	}
	t := terms{ed: v(c.Ed), es: v(c.Es), er: v(c.Er)}
	if c.HasThru {
		t.ex, t.et = v(c.Ex), v(c.Et)
	}
	return t, true
}

func (c *Calibration) rfCovers(f []float64, need21 bool) bool {
	if !c.rfValid() || len(f) == 0 || (need21 && !c.HasThru) {
		return false
	}
	for _, x := range f {
		t, ok := c.rfAt(x)
		if !ok || bad(t.er) || cmplx.Abs(t.er) < rfCalEpsilon ||
			(need21 && (bad(t.et) || cmplx.Abs(t.et) < rfCalEpsilon)) {
			return false
		}
	}
	return true
}

// Correct into fresh arrays: a single bad sample rejects the whole sweep,
// leaving input untouched. S21 is forward tracking/isolation, not full SOLT.
func (c *Calibration) rfApply(f []float64, a, b []complex128) ([]complex128, []complex128, error) {
	if !rfFinite(a, len(f)) || (b != nil && !rfFinite(b, len(f))) || !c.rfCovers(f, b != nil) {
		return nil, nil, fmt.Errorf("calibration does not cover the actual F1 sweep")
	}
	x := make([]complex128, len(f))
	var y []complex128
	if b != nil {
		y = make([]complex128, len(f))
	}
	for i, hz := range f {
		t, _ := c.rfAt(hz)
		d := a[i] - t.ed
		den := t.er + t.es*d
		if bad(den) || cmplx.Abs(den) < rfCalEpsilon {
			return nil, nil, fmt.Errorf("singular S11 correction at %.0f Hz", hz)
		}
		x[i] = d / den
		if y != nil {
			y[i] = (b[i] - t.ex) / t.et
		}
		if bad(x[i]) || (y != nil && bad(y[i])) {
			return nil, nil, fmt.Errorf("invalid corrected F1 sample at %.0f Hz", hz)
		}
	}
	return x, y, nil
}
