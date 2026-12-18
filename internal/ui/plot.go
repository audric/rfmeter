// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"fmt"
	"image"
	"math"
	"time"

	"gioui.org/layout"
	"gioui.org/widget/material"

	"rfmeter/internal/meter"
	"rfmeter/internal/state"
)

// Plot renders dBm against time for the last WindowSec seconds, with the
// distribution of the same samples alongside on a shared dBm axis.
type Plot struct {
	WindowSec  float64 // visible window, default 60
	yMin, yMax float64 // raw autoscale range, before snapping to ticks
	yInit      bool
	Paused     bool
}

// NewPlot returns a Plot with sane defaults.
func NewPlot() *Plot { return &Plot{WindowSec: 60} }

// niceStep returns the 1-2-5 step that splits span into about target
// divisions.
func niceStep(span float64, target int) float64 {
	if span <= 0 || target < 1 {
		return 1
	}
	raw := span / float64(target)
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	switch n := raw / mag; {
	case n <= 1:
		return mag
	case n <= 2:
		return 2 * mag
	case n <= 5:
		return 5 * mag
	}
	return 10 * mag
}

// niceRange widens [lo, hi] to whole multiples of a 1-2-5 step, so the
// graticule lines fall on round dBm values.
func niceRange(lo, hi float64) (nlo, nhi, step float64) {
	if hi-lo < 2 {
		mid := (lo + hi) / 2
		lo, hi = mid-1, mid+1
	}
	step = niceStep(hi-lo, 5)
	nlo = math.Floor(lo/step) * step
	nhi = math.Ceil(hi/step) * step
	return nlo, nhi, step
}

// binLevels counts frames into n equal dBm bins spanning [lo, hi).
// Bin 0 is the lowest level.
func binLevels(frames []meter.Frame, lo, hi float64, n int) []int {
	bins := make([]int, max(n, 0))
	if n <= 0 || hi <= lo {
		return bins
	}
	for _, f := range frames {
		i := int((f.DBm - lo) / (hi - lo) * float64(n))
		if i < 0 || i >= n {
			continue
		}
		bins[i]++
	}
	return bins
}

// Layout draws the trace and distribution panel. Frames must be sorted
// by T ascending. idleMsg is shown in place of a trace when there are no
// frames.
func (p *Plot) Layout(gtx layout.Context, th *material.Theme, frames []meter.Frame, st state.Stats, idleMsg string) layout.Dimensions {
	size := gtx.Constraints.Max
	return panel(gtx, 0, func(gtx layout.Context) layout.Dimensions {
		p.draw(gtx, th, frames, st, idleMsg, size)
		return layout.Dimensions{Size: size}
	})
}

func (p *Plot) draw(gtx layout.Context, th *material.Theme, frames []meter.Frame, st state.Stats, idleMsg string, size image.Point) {
	pad := gtx.Dp(12)
	headH := gtx.Dp(22)
	gutterL := gtx.Dp(40)
	gutterB := gtx.Dp(18)
	gap := gtx.Dp(10)
	distW := min(max(size.X/6, gtx.Dp(72)), gtx.Dp(150))

	trace := image.Rect(pad+gutterL, pad+headH, size.X-pad-gap-distW, size.Y-pad-gutterB)
	dist := image.Rect(trace.Max.X+gap, trace.Min.Y, size.X-pad, trace.Max.Y)
	if trace.Dx() < 20 || trace.Dy() < 20 {
		return
	}
	cw, ch := trace.Dx(), trace.Dy()

	if len(frames) > 0 && !p.Paused {
		p.adjustYRange(frames)
	}
	if !p.yInit {
		p.yMin, p.yMax = -60, 0
	}
	lo, hi, step := niceRange(p.yMin, p.yMax)
	yOf := func(dbm float64) int {
		return trace.Max.Y - 1 - int((dbm-lo)/(hi-lo)*float64(ch-1))
	}

	// Headings.
	textAt(gtx, caption(th, "Power over time"), image.Pt(trace.Min.X, pad), 0, 0)
	textAt(gtx, sans(th, "dBm", 9, colTextMute), image.Pt(trace.Min.X-gtx.Dp(6), trace.Min.Y-gtx.Dp(5)), 1, 1)
	textAt(gtx, caption(th, "Distribution"), image.Pt(dist.Min.X, pad), 0, 0)
	scale := fmt.Sprintf("%g dB/div", step)
	if p.Paused {
		scale = "HOLD  ·  " + scale
	}
	scaleCol := colTextMute
	if p.Paused {
		scaleCol = colAccent
	}
	textAt(gtx, sansM(th, scale, 10, scaleCol), image.Pt(trace.Max.X, pad), 1, 0)

	fill(gtx, colScreen, trace)
	fill(gtx, colScreen, dist)

	// Horizontal graticule + dBm axis, shared by both canvases.
	for v := lo; v <= hi+step/2; v += step {
		y := yOf(v)
		fill(gtx, colGrid, image.Rect(trace.Min.X, y, trace.Max.X, y+1))
		fill(gtx, colGrid, image.Rect(dist.Min.X, y, dist.Max.X, y+1))
		textAt(gtx, mono(th, minus(fmt.Sprintf("%g", v)), 10, colTextDim),
			image.Pt(trace.Min.X-gtx.Dp(6), y), 1, 0.5)
	}

	if len(frames) == 0 {
		drawBorder(gtx, trace, colLine)
		drawBorder(gtx, dist, colLine)
		textAt(gtx, sans(th, idleMsg, 13, colTextMute),
			image.Pt(trace.Min.X+cw/2, trace.Min.Y+ch/2), 0.5, 0.5)
		return
	}

	// Time axis. If less than a full window has been captured, the axis
	// shrinks to the captured span so the trace always fills the canvas.
	tNow := frames[len(frames)-1].T
	windowS := math.Min(p.WindowSec, math.Max(tNow.Sub(frames[0].T).Seconds(), 0.1))
	tStart := tNow.Add(-time.Duration(windowS * float64(time.Second)))
	xSpan := float64(tNow.Sub(tStart).Nanoseconds())
	const xTicks = 6
	for i := 0; i <= xTicks; i++ {
		frac := float64(i) / xTicks
		x := trace.Min.X + int(frac*float64(cw-1))
		fill(gtx, colGrid, image.Rect(x, trace.Min.Y, x+1, trace.Max.Y))
		secsAgo := windowS * (1 - frac)
		lbl, ax := minus(fmt.Sprintf("-%.0f s", secsAgo)), float32(0.5)
		if step := windowS / xTicks; math.Abs(step-math.Round(step)) > 0.05 {
			lbl = minus(fmt.Sprintf("-%.1f s", secsAgo))
		}
		if i == xTicks {
			lbl, ax = "now", 1
		}
		textAt(gtx, mono(th, lbl, 10, colTextDim), image.Pt(x, trace.Max.Y+gtx.Dp(4)), ax, 0)
	}

	// Trace: one min..max column per pixel, so no sample is ever skipped
	// however many arrive per pixel. Where samples are sparser than
	// pixels (slow sample rates), each value is held until the next, so
	// the trace is a continuous stepped line rather than loose ticks.
	type bucket struct {
		lo, hi, last float64
		has          bool
	}
	buckets := make([]bucket, cw)
	for _, f := range frames {
		if f.T.Before(tStart) {
			continue
		}
		bi := int(float64(f.T.Sub(tStart).Nanoseconds()) / xSpan * float64(cw-1))
		if bi < 0 || bi >= cw {
			continue
		}
		b := &buckets[bi]
		if !b.has {
			*b = bucket{lo: f.DBm, hi: f.DBm, last: f.DBm, has: true}
			continue
		}
		b.lo, b.hi, b.last = math.Min(b.lo, f.DBm), math.Max(b.hi, f.DBm), f.DBm
	}
	clamp := func(y int) int { return min(max(y, trace.Min.Y), trace.Max.Y-1) }
	thick := max(gtx.Dp(2), 2)
	prev := -1
	for x := range buckets {
		b := buckets[x]
		if !b.has {
			continue
		}
		yTop, yBot := clamp(yOf(b.hi)), clamp(yOf(b.lo))
		// Join to the previous column so the trace reads as a line.
		if prev >= 0 {
			pt, pb := clamp(yOf(buckets[prev].hi)), clamp(yOf(buckets[prev].lo))
			if x-prev > 1 {
				// Hold the previous value across the empty columns.
				pt = clamp(yOf(buckets[prev].last))
				pb = pt
				fill(gtx, colAccent, image.Rect(trace.Min.X+prev+1, pt, trace.Min.X+x, pt+thick))
			}
			if pb < yTop {
				yTop = pb
			} else if pt > yBot {
				yBot = pt + thick
			}
		}
		if yBot-yTop < thick {
			yBot = yTop + thick
		}
		fill(gtx, colAccent, image.Rect(trace.Min.X+x, yTop, trace.Min.X+x+1, yBot))
		prev = x
	}

	// Distribution: horizontal bars, one per few pixels of dBm axis.
	binPx := max(gtx.Dp(3), 2)
	n := ch / binPx
	bins := binLevels(frames, lo, hi, n)
	peak := 0
	for _, c := range bins {
		peak = max(peak, c)
	}
	if peak > 0 {
		for i, c := range bins {
			if c == 0 {
				continue
			}
			w := max(int(float64(c)/float64(peak)*float64(dist.Dx()-4)), 1)
			yb := trace.Max.Y - i*ch/n
			yt := trace.Max.Y - (i+1)*ch/n
			fill(gtx, colAccentDim, image.Rect(dist.Min.X+1, yt+1, dist.Min.X+1+w, yb))
		}
	}

	// Average marker across both canvases.
	if st.N > 0 && st.MeanDBm > lo && st.MeanDBm < hi {
		y := yOf(st.MeanDBm)
		dash := gtx.Dp(6)
		for x := trace.Min.X; x < trace.Max.X; x += 2 * dash {
			fill(gtx, withAlpha(colText, 0x70), image.Rect(x, y, min(x+dash, trace.Max.X), y+1))
		}
		fill(gtx, colText, image.Rect(dist.Min.X, y, dist.Max.X, y+1))
		textAt(gtx, sansM(th, "AVG", 9, colText), image.Pt(dist.Max.X-gtx.Dp(4), y-gtx.Dp(2)), 1, 1)
	}

	drawBorder(gtx, trace, colLine)
	drawBorder(gtx, dist, colLine)
}

func (p *Plot) adjustYRange(frames []meter.Frame) {
	curMin, curMax := frames[0].DBm, frames[0].DBm
	for _, f := range frames {
		curMin = math.Min(curMin, f.DBm)
		curMax = math.Max(curMax, f.DBm)
	}
	curMin -= 1
	curMax += 1
	if !p.yInit {
		p.yMin, p.yMax, p.yInit = curMin, curMax, true
		return
	}
	// Hysteresis: rescale only when the data leaves the range by a clear
	// margin, or shrinks to under half of it, so the axis does not twitch.
	margin := (p.yMax - p.yMin) * 0.1
	if curMin < p.yMin-margin || curMax > p.yMax+margin || curMax-curMin < (p.yMax-p.yMin)*0.5 {
		p.yMin, p.yMax = curMin, curMax
	}
}
