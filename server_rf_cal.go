package main

import (
	"context"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Called with a.mu held, only after the actual grid is known.
// Prefer narrow range, then densest sampling, then newest file.
func (a *App) pickRFCal(freq []float64, need21 bool) *Calibration {
	var best *Calibration
	for _, c := range a.cals {
		if !a.rfCalActive[c.ID] || !c.rfCovers(freq, need21) {
			continue
		}
		if best == nil || c.Hi-c.Lo < best.Hi-best.Lo ||
			(c.Hi-c.Lo == best.Hi-best.Lo && (c.Points > best.Points || c.Points == best.Points && c.ID > best.ID)) {
			best = c
		}
	}
	return best
}

func (a *App) beginRFCal(dev *Device, name string, lo, hi float64, thru bool, points, avg int) (any, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.dev != dev || a.file != nil {
		return nil, userError("F1 connection changed.")
	}
	if a.cal != nil && a.cal.busy {
		return nil, userError("Calibration measurement in progress.")
	}
	if points == 0 {
		points = a.settings.Points
	}
	if avg == 0 {
		avg = 2
	}
	if err := dev.validateRange(lo, hi); err != nil {
		return nil, err
	}
	if lo != math.Trunc(lo) || hi != math.Trunc(hi) || points < 2 || points > 6401 || hi-lo < float64(points-1) || avg < 1 || avg > 32 {
		return nil, userError("Use integer-Hz endpoints, 2–6401 distinct points, and 1–32 averages.")
	}
	if name = strings.TrimSpace(name); name == "" {
		name = "F1 custom"
	}
	rg := CalRange{Name: name, Lo: lo, Hi: hi, Points: points}
	a.invalidateRFTools()
	a.cal = &calSession{r: rg, thru: thru, rfDev: dev, avg: avg}
	return map[string]any{"range": rg, "step": 0, "rf": true}, nil
}

func (a *App) measureRFCal(ctx context.Context, dev *Device, accept bool) (any, error) {
	a.mu.Lock()
	c := a.cal
	if c == nil || c.rfDev != dev || a.dev != dev || c.busy || accept {
		a.mu.Unlock()
		return nil, userError("No available F1 calibration step; invalid measurements cannot be ignored.")
	}
	step := c.step
	c.busy = true
	a.progress = 0
	a.mu.Unlock()
	f, s11, s21, err := dev.ScanGrid(ctx, c.r.Lo, c.r.Hi, c.r.Points, c.avg, true, c.thru && step >= 3, a.progressFor(dev))
	if err != nil && dev.Dead() != nil {
		a.dropDead(dev)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	c.busy = false
	if a.dev != dev || a.cal != c || ctx.Err() != nil {
		return nil, userError("Calibration canceled or connection changed.")
	}
	if err != nil {
		return nil, err
	}
	if !validRFCalGrid(f) || len(f) != c.r.Points || !rfFinite(s11, len(f)) ||
		(step >= 3 && !rfFinite(s21, len(f))) || (step != 0 && !slices.Equal(f, c.freq)) {
		return nil, userError("Calibration sweep grid or samples changed; measure this step again.")
	}
	var done *Calibration
	var warn int
	switch step {
	case 0:
		c.freq, c.open = f, s11
	case 1:
		warn = checkPart(1, c.open, s11, nil)
		if warn == 0 {
			c.short = s11
		}
	case 2:
		warn = checkPart(2, c.open, c.short, s11)
		if warn == 0 {
			done, err = computeRFCal(f, c.open, c.short, s11, nil, nil)
			if err == nil {
				c.load = s11
			}
			if c.thru {
				done = nil
			}
		}
	case 3:
		// ISO must be measured separately, with both ports terminated.
		c.leak = s21
	case 4:
		done, err = computeRFCal(f, c.open, c.short, c.load, c.leak, s21)
	default:
		return nil, userError("Invalid F1 calibration step.")
	}
	if err != nil {
		return nil, err
	}
	if warn != 0 {
		return map[string]any{"step": step, "warn": warn}, nil
	}
	if done == nil {
		c.step++
		return map[string]any{"step": c.step, "warn": 0}, nil
	}
	done.Name, done.Created = c.r.Name, time.Now().Format("2006-01-02 15.04.05")
	if err := a.store.SaveRFCal(done); err != nil {
		return nil, err
	}
	// Supersede same-range records for this session, keeping files available.
	for _, old := range a.cals {
		if old.Lo == done.Lo && old.Hi == done.Hi && old.HasThru == done.HasThru {
			delete(a.rfCalActive, old.ID)
		}
	}
	a.rfCalActive[done.ID] = true
	a.invalidateRFTools()
	a.cals = a.store.Cals()
	a.cal = nil
	return map[string]any{"done": true, "range": c.r, "thru": c.thru}, nil
}

func (a *App) apiCalActivate(r *http.Request) (any, error) {
	q, err := body[struct {
		ID     string
		Active bool
	}](r)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.dev == nil || !a.dev.rfToolbox || a.file != nil || a.cal != nil {
		return nil, userError("F1 calibration activation needs a connected F1 with no calibration in progress.")
	}
	for _, c := range a.cals {
		if c.ID == q.ID && c.rfValid() {
			if q.Active {
				// Make the user's choice unambiguous for identical ranges/model.
				for _, old := range a.cals {
					if old.Lo == c.Lo && old.Hi == c.Hi && old.HasThru == c.HasThru {
						delete(a.rfCalActive, old.ID)
					}
				}
				a.rfCalActive[c.ID] = true
			} else {
				delete(a.rfCalActive, c.ID)
			}
			a.invalidateRFTools()
			return nil, nil
		}
	}
	return nil, userError("No such F1 calibration.")
}
