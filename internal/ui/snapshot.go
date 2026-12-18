// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"fmt"
	"math"
	"path/filepath"
	"time"

	"github.com/fogleman/gg"
	"github.com/golang/freetype/truetype"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomedium"

	"rfmeter/internal/meter"
	"rfmeter/internal/state"
)

// SnapshotData is everything needed to render a PNG offline.
type SnapshotData struct {
	Reading Reading
	Frames  []meter.Frame
	Stats   state.Stats
	WindowS float64
	Page    byte
}

// The saved image uses the same two embedded typefaces as the live
// panel, so it never depends on fonts installed on the machine (the
// fallback when a system font was missing used to be a tiny fixed
// bitmap face that ignored the requested size).
var (
	snapshotFont     = mustParseFont(gomedium.TTF)
	snapshotMonoFont = mustParseFont(monoMediumTTF)
)

func mustParseFont(ttf []byte) *truetype.Font {
	f, err := truetype.Parse(ttf)
	if err != nil {
		panic("snapshot: parse embedded font: " + err.Error())
	}
	return f
}

// snapshotFace returns the label typeface at the given point size.
func snapshotFace(size float64) font.Face {
	return truetype.NewFace(snapshotFont, &truetype.Options{Size: size})
}

// snapshotMonoFace returns the numeric typeface at the given point size.
func snapshotMonoFace(size float64) font.Face {
	return truetype.NewFace(snapshotMonoFont, &truetype.Options{Size: size})
}

// snapText draws s anchored at (ax, ay) and returns its width.
func snapText(dc *gg.Context, face font.Face, col interface{ RGBA() (r, g, b, a uint32) }, s string, x, y, ax, ay float64) float64 {
	dc.SetFontFace(face)
	dc.SetColor(col)
	dc.DrawStringAnchored(s, x, y, ax, ay)
	w, _ := dc.MeasureString(s)
	return w
}

// Snapshot renders the measurement as a 1920×1080 image laid out like
// the live panel and saves it to dir as
// rfmeter_snapshot_YYYYMMDD_HHMMSS.png. Returns the file path.
func Snapshot(dir string, d SnapshotData) (string, error) {
	const W, H = 1920, 1080
	const mx = 70.0 // side margin
	now := time.Now()
	dc := gg.NewContext(W, H)
	dc.SetColor(colBg)
	dc.Clear()

	// Reading.
	r := d.Reading
	snapText(dc, snapshotFace(22), colTextMute, "POWER", mx, 70, 0, 0.5)
	ctx := "Band " + bandLabel(r.FreqMHz)
	if r.OffsetKnown {
		ctx += minus(fmt.Sprintf("  ·  offset %+.1f dB  ·  %+.1f dBm at connector", r.OffsetDB, inputLevel(r)))
	}
	snapText(dc, snapshotFace(24), colTextDim, ctx, mx+110, 70, 0, 0.5)
	value, linear := "−−.−", "no reading"
	if r.Valid {
		value, linear = minus(fmt.Sprintf("%+.1f", r.DBm)), formatPower(linearPower(r))
	}
	vw := snapText(dc, snapshotMonoFace(130), colText, value, mx-6, 175, 0, 0.5)
	snapText(dc, snapshotFace(46), colTextDim, "dBm", mx+vw+18, 195, 0, 0.5)
	snapText(dc, snapshotMonoFace(36), colTextDim, linear, mx, 275, 0, 0.5)

	// Window statistics.
	stat := func(i int, name, v, unit string) {
		x := W - mx - float64(4-i)*250
		dc.SetColor(colLineHi)
		dc.DrawRectangle(x, 120, 2, 110)
		dc.Fill()
		snapText(dc, snapshotFace(22), colTextMute, name, x+24, 135, 0, 0.5)
		w := snapText(dc, snapshotMonoFace(44), colText, v, x+24, 195, 0, 0.5)
		snapText(dc, snapshotFace(22), colTextMute, unit, x+24+w+10, 203, 0, 0.5)
	}
	sv := func(v float64, signed bool) string {
		switch {
		case d.Stats.N == 0:
			return "—"
		case signed:
			return minus(fmt.Sprintf("%+.1f", v))
		}
		return fmt.Sprintf("%.1f", v)
	}
	snapText(dc, snapshotFace(22), colTextMute,
		fmt.Sprintf("LAST %.0f S  ·  %d SAMPLES", d.WindowS, d.Stats.N), W-mx-1000+24, 70, 0, 0.5)
	stat(0, "MIN", sv(d.Stats.MinDBm, true), "dBm")
	stat(1, "MAX", sv(d.Stats.MaxDBm, true), "dBm")
	stat(2, "AVERAGE", sv(d.Stats.MeanDBm, true), "dBm")
	stat(3, "SPAN", sv(d.Stats.MaxDBm-d.Stats.MinDBm, false), "dB")

	// Trace and distribution canvases.
	const (
		tx0, tx1 = mx + 80, 1500.0
		dx0, dx1 = 1530.0, W - mx
		py0, py1 = 370.0, 980.0
	)
	snapText(dc, snapshotFace(22), colTextMute, "POWER OVER TIME", tx0, py0-26, 0, 0.5)
	snapText(dc, snapshotFace(22), colTextMute, "DISTRIBUTION", dx0, py0-26, 0, 0.5)
	dc.SetColor(colScreen)
	dc.DrawRectangle(tx0, py0, tx1-tx0, py1-py0)
	dc.DrawRectangle(dx0, py0, dx1-dx0, py1-py0)
	dc.Fill()
	if len(d.Frames) > 0 {
		drawSnapshotPlot(dc, d, tx0, tx1, dx0, dx1, py0, py1)
	}
	dc.SetColor(colLineHi)
	dc.SetLineWidth(1)
	dc.DrawRectangle(tx0+0.5, py0+0.5, tx1-tx0-1, py1-py0-1)
	dc.DrawRectangle(dx0+0.5, py0+0.5, dx1-dx0-1, py1-py0-1)
	dc.Stroke()

	snapText(dc, snapshotFace(20), colTextMute,
		"rfmeter  ·  USB RF Power Meter V3  ·  "+now.Format("2006-01-02 15:04:05"), W-mx, H-28, 1, 0.5)

	path := filepath.Join(dir, fmt.Sprintf("rfmeter_snapshot_%s.png", now.Format("20060102_150405")))
	if err := dc.SavePNG(path); err != nil {
		return "", err
	}
	return path, nil
}

// drawSnapshotPlot draws graticule, axes, trace, distribution and the
// average marker into the two canvases.
func drawSnapshotPlot(dc *gg.Context, d SnapshotData, tx0, tx1, dx0, dx1, py0, py1 float64) {
	frames := d.Frames
	tNow := frames[len(frames)-1].T
	windowS := math.Min(d.WindowS, math.Max(tNow.Sub(frames[0].T).Seconds(), 0.1))
	tStart := tNow.Add(-time.Duration(windowS * float64(time.Second)))

	lo, hi, step := niceRange(d.Stats.MinDBm-1, d.Stats.MaxDBm+1)
	yOf := func(dbm float64) float64 { return py1 - (dbm-lo)/(hi-lo)*(py1-py0) }
	tick := snapshotMonoFace(20)

	dc.SetLineWidth(1)
	for v := lo; v <= hi+step/2; v += step {
		y := math.Round(yOf(v)) + 0.5
		dc.SetColor(colGrid)
		dc.DrawLine(tx0, y, tx1, y)
		dc.DrawLine(dx0, y, dx1, y)
		dc.Stroke()
		snapText(dc, tick, colTextDim, minus(fmt.Sprintf("%g", v)), tx0-12, y, 1, 0.5)
	}
	snapText(dc, snapshotFace(18), colTextMute, "dBm", tx0-12, py0-26, 1, 0.5)
	const xTicks = 6
	for i := 0; i <= xTicks; i++ {
		frac := float64(i) / xTicks
		x := math.Round(tx0+frac*(tx1-tx0)) + 0.5
		dc.SetColor(colGrid)
		dc.DrawLine(x, py0, x, py1)
		dc.Stroke()
		lbl, ax := minus(fmt.Sprintf("-%.0f s", windowS*(1-frac))), 0.5
		if i == xTicks {
			lbl, ax = "now", 1
		}
		snapText(dc, tick, colTextDim, lbl, x, py1+22, ax, 0.5)
	}

	// Trace.
	dc.SetColor(colAccent)
	dc.SetLineWidth(2)
	first := true
	for _, f := range frames {
		if f.T.Before(tStart) {
			continue
		}
		x := tx0 + f.T.Sub(tStart).Seconds()/windowS*(tx1-tx0)
		if y := yOf(f.DBm); first {
			dc.MoveTo(x, y)
			first = false
		} else {
			dc.LineTo(x, y)
		}
	}
	dc.Stroke()

	// Distribution.
	const n = 120
	bins := binLevels(frames, lo, hi, n)
	peak := 0
	for _, c := range bins {
		peak = max(peak, c)
	}
	dc.SetColor(colAccentDim)
	binH := (py1 - py0) / n
	for i, c := range bins {
		if c == 0 {
			continue
		}
		w := float64(c) / float64(peak) * (dx1 - dx0 - 8)
		dc.DrawRectangle(dx0+2, py1-float64(i+1)*binH+1, math.Max(w, 2), binH-1)
	}
	dc.Fill()

	// Average marker.
	if y := math.Round(yOf(d.Stats.MeanDBm)) + 0.5; d.Stats.N > 0 && y > py0 && y < py1 {
		dc.SetColor(colText)
		dc.SetLineWidth(1)
		dc.SetDash(10, 10)
		dc.DrawLine(tx0, y, tx1, y)
		dc.Stroke()
		dc.SetDash()
		dc.DrawLine(dx0, y, dx1, y)
		dc.Stroke()
		snapText(dc, snapshotFace(18), colText, "AVG", dx1-10, y-14, 1, 0.5)
	}
}
