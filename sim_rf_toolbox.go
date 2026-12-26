package main

// Wire-level simulator for the DD1 subset of the F1 PC Link protocol.
// RF values are synthetic, not a model of the actual F1 receiver.
import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type simRFToolboxState struct {
	lo, hi   int64
	n        int
	s11, s21 []complex128
}

func newSimRFToolbox(slow bool) *Sim {
	s := newSim(slow)
	s.rfToolbox = &simRFToolboxState{lo: 1000000, hi: 30000000, n: 101}
	s.maxPts, s.noBinary, s.calOn = rfToolboxPoints, true, false
	return s
}

func (s *Sim) runRFToolbox(line string) {
	if line == "" {
		return
	}
	s.log = append(s.log, line)
	r := s.rfToolbox
	nl := func(v string) { s.out.WriteString(v + "\r\n") }
	stream := func(mask int) {
		for i := 0; i < r.n; i++ {
			var row []string
			if mask&1 != 0 {
				row = append(row, fmt.Sprint(rfGridHz(r.lo, r.hi, r.n, i)))
			}
			if mask&2 != 0 {
				v := r.s11[i]
				row = append(row, fmt.Sprintf("%.6e %.6e", real(v), imag(v)))
			}
			if mask&4 != 0 {
				v := r.s21[i]
				row = append(row, fmt.Sprintf("%.6e %.6e", real(v), imag(v)))
			}
			nl(strings.Join(row, " "))
		}
	}
	switch line {
	case "version":
		nl("0.3.0")
	case "info":
		nl("NanoVNA-F")
		nl("DipStick-F V0.3-USB-alpha2")
		nl("50 kHz - 1300 MHz; 201 points; S11 S21")
	case "help":
		nl("help version info ping sweep scan frequencies data pause resume cal")
	case "ping":
		nl("pong")
	case "cal":
		if s.calOn {
			nl("Device correction ON (S11 active, S21 selected slot)")
		} else {
			nl("RAW (host calibration)")
		}
	case "cal off", "cal on":
		s.calOn = line == "cal on"
		r.s11, r.s21 = nil, nil
	case "pause", "resume":
	case "sweep":
		nl(fmt.Sprintf("%d %d %d", r.lo, r.hi, r.n))
	case "frequencies":
		stream(1)
	case "data 0", "data 1":
		if len(r.s11) == 0 {
			nl("ERR: no complete scan")
			return
		}
		if line == "data 0" {
			stream(2)
		} else {
			stream(4)
		}
	default:
		f := strings.Fields(line)
		if len(f) < 4 || len(f) > 5 || f[0] != "scan" {
			nl("ERR: unsupported command")
			return
		}
		r.s11, r.s21 = nil, nil
		var values [4]int64
		for i, v := range f[1:] {
			x, e := strconv.ParseInt(v, 10, 64)
			if e != nil {
				nl("ERR: scan start stop [points] [mask]")
				return
			}
			values[i] = x
		}
		lo, hi, n, mask := values[0], values[1], int(values[2]), int(values[3])
		if lo < rfToolboxMinHz || hi > rfToolboxMaxHz || n < 2 || n > rfToolboxPoints || hi-lo < int64(n-1) || mask < 0 || mask > 7 {
			nl("ERR: range or points (50000..1300000000 Hz, 2..201)")
			return
		}
		r.lo, r.hi, r.n = lo, hi, n
		if mask == 1 {
			stream(1)
			return
		}
		if s.calOn {
			nl("ERR: calibration unavailable for range; use cal off or calibrate")
			return
		}
		if s.slow {
			s.mu.Unlock()
			time.Sleep(time.Duration(n) * time.Millisecond)
			s.mu.Lock()
		}
		r.s11, r.s21 = make([]complex128, n), make([]complex128, n)
		for i := 0; i < n; i++ {
			r.s11[i], r.s21[i] = s.measure(float64(rfGridHz(lo, hi, n, i)), false)
		}
		if mask != 0 {
			stream(mask)
		}
	}
}
