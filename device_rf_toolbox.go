package main

// DD1: NanoVNA-F1 DipStick RF Toolbox PC Link, protocol 0.3.0.
// GPL-3.0-or-later. The instrument emits ASCII rows without echo, and always
// acquires both channels sequentially. Its nominal frequencies are integer Hz.
// Never request device correction: DD2 and later correct RAW samples on the PC.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	rfToolboxMinHz   = 50000
	rfToolboxMaxHz   = 1300000000
	rfToolboxPoints  = 201
	rfToolboxProfile = "dipstick-rf-toolbox-f1"
)

func (d *Device) openRFToolbox(info string) error {
	lines := strings.Split(strings.ReplaceAll(info, "\r", ""), "\n")
	if len(lines) != 3 || lines[0] != "NanoVNA-F" ||
		lines[1] != "DipStick-F V0.3-USB-alpha2" ||
		lines[2] != "50 kHz - 1300 MHz; 201 points; S11 S21" || d.Version != "0.3.0" {
		return fmt.Errorf("unsupported DipStick PC Link identity: %q (RF Toolbox RC1 supports F1 PC Link 0.3.0 only)", info)
	}
	d.rfToolbox = true // already positively identified; enforce F1 framing/size limits
	const timeout = 3 * time.Second
	help, err := d.rfCommand("help", timeout)
	if err != nil {
		return err
	}
	for _, cmd := range strings.Fields("ping scan cal frequencies data") {
		if !strings.Contains(" "+help+" ", " "+cmd+" ") {
			return fmt.Errorf("RF Toolbox is missing %s", cmd)
		}
	}
	if r, e := d.rfCommand("ping", timeout); e != nil || r != "pong" {
		return fmt.Errorf("RF Toolbox ping failed: %q, %v", r, e)
	}
	if r, e := d.rfCommand("cal off", timeout); e != nil || r != "" {
		return fmt.Errorf("RF Toolbox could not select RAW: %q, %v", r, e)
	}
	if r, e := d.rfCommand("cal", timeout); e != nil || r != "RAW (host calibration)" {
		return fmt.Errorf("RF Toolbox RAW state not confirmed: %q, %v", r, e)
	}
	d.rfToolbox = true
	d.Board = "NanoVNA-F1 / DipStick RF Toolbox"
	d.MaxPoints = rfToolboxPoints
	d.DevCal = false
	return nil
}

var errRFClosing = errors.New("F1 disconnect requested; sweep discarded")

// A command is never followed by a new command until a complete prompt
// has arrived. A missing or ambiguous prompt poisons the connection.
// The Port contract uses short reads; cap absolute elapsed time as well as
// idle time so a stream of noise cannot keep a command alive indefinitely.
func (d *Device) rfCommand(line string, timeout time.Duration) (string, error) {
	if d.dead != nil {
		return "", d.dead
	}
	if d.rfClosing.Load() {
		return "", errRFClosing
	}
	if err := d.send(line); err != nil {
		return "", err
	}
	deadline := time.Now().Add(timeout)
	for {
		if time.Now().After(deadline) {
			return "", d.fail(fmt.Errorf("F1 response timeout for %s; reconnect PC Link", strings.Fields(line)[0]))
		}
		if _, err := d.fill(); err != nil {
			return "", err
		}
		if i := bytes.Index(d.buf, []byte(prompt)); i >= 0 {
			// PC Link's prompt is a complete suffix, at the start of a line
			// (or the entire reply to cal off). Reject concatenated replies.
			if i+len(prompt) != len(d.buf) || i > 0 && d.buf[i-1] != '\n' && d.buf[i-1] != '\r' {
				return "", d.fail(errors.New("F1 ambiguous response framing; reconnect PC Link"))
			}
			return d.commandReply(line), nil
		}
	}
}

func (d *Device) rfReady(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if d.rfClosing.Load() {
		return errRFClosing
	}
	const t = 3 * time.Second
	r, e := d.rfCommand("ping", t)
	if e != nil {
		return e
	}
	if r != "pong" {
		return d.fail(errors.New("F1 ping mismatch; reconnect PC Link"))
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	r, e = d.rfCommand("cal", t)
	if e != nil {
		return e
	}
	if r != "RAW (host calibration)" {
		return d.fail(errors.New("F1 RAW state changed; reconnect PC Link, then verify and reactivate your PC calibration"))
	}
	return nil
}

func (d *Device) limits() (float64, float64) {
	if d.rfToolbox {
		return rfToolboxMinHz, rfToolboxMaxHz
	}
	return 10e3, maxFreq
}

func (d *Device) validateRange(f0, f1 float64) error {
	lo, hi := d.limits()
	if !(f0 >= lo && f1 >= f0 && f1 <= hi) {
		return fmt.Errorf("the sweep must be between %.6g and %.6g MHz, low end first", lo/1e6, hi/1e6)
	}
	return nil
}

// ScanGrid is the original acquisition interface plus the actual nominal
// frequencies returned by PC Link. Other instruments retain their old grid.
func (d *Device) ScanGrid(ctx context.Context, f0, f1 float64, n, avg int, raw, want21 bool, progress func(float64)) (freq []float64, s11, s21 []complex128, err error) {
	if d.rfToolbox {
		return d.scanRFToolbox(ctx, f0, f1, n, avg, want21, progress)
	}
	s11, s21, err = d.Scan(ctx, f0, f1, n, avg, raw, want21, progress)
	return
}

func rfGridHz(lo, hi int64, n, i int) int64 {
	return lo + (hi-lo)*int64(i)/int64(n-1)
}

// parseRFToolboxScan requires a complete, strictly matching grid, not merely
// the correct number of rows. Genuine zero is valid; NaN/Inf and partial
// results invalidate the entire sweep.
func parseRFToolboxScan(reply string, lo, hi int64, n int, want21 bool) ([]float64, []complex128, []complex128, error) {
	if strings.HasPrefix(reply, "ERR:") {
		return nil, nil, nil, fmt.Errorf("RF Toolbox: %s", reply)
	}
	lines := strings.Split(reply, "\n")
	if len(lines) != n {
		return nil, nil, nil, fmt.Errorf("RF Toolbox: expected %d rows, received %d", n, len(lines))
	}
	freq, s11 := make([]float64, n), make([]complex128, n)
	var s21 []complex128
	cols := 3
	if want21 {
		s21, cols = make([]complex128, n), 5
	}
	for i, line := range lines {
		f := strings.Fields(line)
		if len(f) != cols {
			return nil, nil, nil, fmt.Errorf("RF Toolbox: invalid row %d", i+1)
		}
		hz, err := strconv.ParseInt(f[0], 10, 64)
		if err != nil || hz != rfGridHz(lo, hi, n, i) {
			return nil, nil, nil, fmt.Errorf("RF Toolbox: invalid frequency in row %d", i+1)
		}
		freq[i] = float64(hz)
		var v [4]float64
		for k := 1; k < cols; k++ {
			x, e := strconv.ParseFloat(f[k], 64)
			if e != nil || math.IsNaN(x) || math.IsInf(x, 0) || math.Abs(x) > math.MaxFloat32 {
				return nil, nil, nil, fmt.Errorf("RF Toolbox: invalid complex value in row %d", i+1)
			}
			v[k-1] = x
		}
		s11[i] = complex(v[0], v[1])
		if want21 {
			s21[i] = complex(v[2], v[3])
		}
	}
	return freq, s11, s21, nil
}

func (d *Device) scanRFToolbox(ctx context.Context, f0, f1 float64, n, avg int, want21 bool, progress func(float64)) ([]float64, []complex128, []complex128, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.dead != nil {
		return nil, nil, nil, d.dead
	}
	if err := d.validateRange(f0, f1); err != nil {
		return nil, nil, nil, err
	}
	lo, hi := int64(math.Round(f0)), int64(math.Round(f1))
	tune := f0 == f1
	target := lo
	n = max(2, min(6401, n))
	avg = max(1, min(32, avg))
	if tune {
		n = 2
		if lo == rfToolboxMaxHz {
			lo--
		} else {
			hi++
		}
	}
	if hi-lo < int64(n-1) {
		return nil, nil, nil, fmt.Errorf("RF Toolbox: %d points need at least %d Hz of span; choose fewer points or a wider range", n, n-1)
	}
	if err := d.rfReady(ctx); err != nil {
		return nil, nil, nil, err
	}
	if d.rfClosing.Load() {
		return nil, nil, nil, errRFClosing
	}
	mask := 1 | maskS11
	if want21 {
		mask |= maskS21
	}
	freq, s11 := make([]float64, n), make([]complex128, n)
	var s21 []complex128
	if want21 {
		s21 = make([]complex128, n)
	}
	// Balanced chunks avoid a lone final point. Measure each segment with its
	// actual integer endpoints, retaining its exact reported frequency vector.
	chunks := (n + rfToolboxPoints - 1) / rfToolboxPoints
	for c := 0; c < chunks; c++ {
		a, b := c*n/chunks, (c+1)*n/chunks
		ca, cb := rfGridHz(lo, hi, n, a), rfGridHz(lo, hi, n, b-1)
		count := b - a
		for pass := 0; pass < avg; pass++ {
			if err := ctx.Err(); err != nil {
				return nil, nil, nil, err
			}
			if d.rfClosing.Load() {
				return nil, nil, nil, errRFClosing
			}
			// No asynchronous abort command in PC Link. Wait for the prompt,
			// then honor cancellation; never send a second command mid-scan.
			line := fmt.Sprintf("scan %d %d %d %d", ca, cb, count, mask)
			idle := 15*time.Second + time.Duration(count)*100*time.Millisecond
			reply, err := d.rfCommand(line, idle)
			if err != nil {
				// A missing prompt leaves the stream's state unknown. Require
				// a fresh connection instead of attempting a second scan.
				if errors.Is(err, errRFClosing) {
					return nil, nil, nil, err
				}
				return nil, nil, nil, d.fail(fmt.Errorf("RF Toolbox scan interrupted; reconnect PC Link: %w", err))
			}
			f, v11, v21, err := parseRFToolboxScan(reply, ca, cb, count, want21)
			if err != nil {
				return nil, nil, nil, err
			}
			if err := ctx.Err(); err != nil {
				return nil, nil, nil, err
			}
			if d.rfClosing.Load() {
				return nil, nil, nil, errRFClosing
			}
			for i, hz := range f {
				freq[a+i] = hz
				s11[a+i] += v11[i] / complex(float64(avg), 0)
				if want21 {
					s21[a+i] += v21[i] / complex(float64(avg), 0)
				}
			}
			if progress != nil {
				progress(float64(c*avg+pass+1) / float64(chunks*avg))
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, nil, err
	}
	if d.rfClosing.Load() {
		return nil, nil, nil, errRFClosing
	}
	if tune {
		// Only the target was requested. A neighbor is required by PC Link,
		// but must not be averaged into the target or returned as a fake sample.
		i := 0
		if int64(freq[0]) != target {
			i = 1
		}
		freq, s11 = freq[i:i+1], s11[i:i+1]
		if want21 {
			s21 = s21[i : i+1]
		}
	}
	return freq, s11, s21, nil
}
