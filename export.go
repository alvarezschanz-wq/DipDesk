package main

import (
	"fmt"
	"math"
	"math/cmplx"
	"strings"
)

func unpack(v [][2]float64) []complex128 {
	o := make([]complex128, len(v))
	for i, c := range v {
		o[i] = complex(c[0], c[1])
	}
	return o
}

// touchstone writes .s1p, or .s2p when there is S21. The H4 only measures from
// port 1, so S12 and S22 are written as zero and the file says so.
func touchstone(f0, f1 float64, s11, s21 []complex128, note string, grid ...[]float64) string {
	var b strings.Builder
	n := len(s11)
	fmt.Fprintf(&b, "! %s %s\r\n", appName, appVersion)
	if note != "" {
		fmt.Fprintf(&b, "! %s\r\n", strings.NewReplacer("\r", " ", "\n", " ").Replace(note))
	}
	if s21 != nil {
		b.WriteString("! The NanoVNA measures S11 and S21 only: S12 and S22 are zero here, not measured\r\n")
	}
	b.WriteString("# HZ S RI R 50\r\n")
	for i := 0; i < n; i++ {
		f := math.Round(gridFreq(f0, f1, n, i, grid...))
		if len(grid) > 0 && len(grid[0]) == n {
			fmt.Fprintf(&b, "%.0f %.9g %.9g", f, real(s11[i]), imag(s11[i]))
			if s21 != nil {
				fmt.Fprintf(&b, " %.9g %.9g 0 0 0 0", real(s21[i]), imag(s21[i]))
			}
		} else {
			fmt.Fprintf(&b, "%.0f %.8f %.8f", f, real(s11[i]), imag(s11[i]))
			if s21 != nil {
				fmt.Fprintf(&b, " %.8f %.8f 0 0 0 0", real(s21[i]), imag(s21[i]))
			}
		}
		b.WriteString("\r\n")
	}
	return b.String()
}

func csvTable(f0, f1 float64, s11, s21 []complex128, z0 float64, grid ...[]float64) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Frequency (Hz),S11 real,S11 imaginary,SWR (%.0f ohm),Return loss (dB),R (ohm),X (ohm),|Z| (ohm),Z phase (deg)", z0)
	if s21 != nil {
		b.WriteString(",S21 real,S21 imaginary,S21 gain (dB),S21 phase (deg)")
	}
	b.WriteString("\r\n")
	n := len(s11)
	for i, g := range s11 {
		r := rereference(g, z0)
		d := 1 - g
		if cmplx.Abs(d) < 1e-6 {
			d = 1e-6
		}
		z := 50 * (1 + g) / d
		format := "%.0f,%.6f,%.6f,%.4f,%.3f,%.3f,%.3f,%.3f,%.2f"
		if len(grid) > 0 && len(grid[0]) == n {
			format = "%.0f,%.9g,%.9g,%.4f,%.3f,%.3f,%.3f,%.3f,%.2f"
		}
		fmt.Fprintf(&b, format, math.Round(gridFreq(f0, f1, n, i, grid...)), real(g), imag(g),
			swrOf(r), -20*math.Log10(math.Max(cmplx.Abs(r), 1e-5)), real(z), imag(z), cmplx.Abs(z), cmplx.Phase(z)*180/math.Pi)
		if s21 != nil {
			v := s21[i]
			format := ",%.6f,%.6f,%.3f,%.2f"
			if len(grid) > 0 && len(grid[0]) == n {
				format = ",%.9g,%.9g,%.3f,%.2f"
			}
			fmt.Fprintf(&b, format, real(v), imag(v), gainDB(v), cmplx.Phase(v)*180/math.Pi)
		}
		b.WriteString("\r\n")
	}
	return b.String()
}

// Exact grids must survive exports and Saved Results without being shifted.
// Nil is the legacy uniform representation.
func validExportGrid(freq []float64, lo, hi float64, n int) bool {
	if len(freq) == 0 {
		return true
	}
	if len(freq) != n || freq[0] != lo || freq[n-1] != hi {
		return false
	}
	for i, f := range freq {
		if math.IsNaN(f) || math.IsInf(f, 0) || (i > 0 && f <= freq[i-1]) {
			return false
		}
	}
	return true
}
