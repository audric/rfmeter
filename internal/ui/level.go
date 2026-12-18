// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/widget/material"
)

// The meter's detector is damaged above 0 dBm at its connector. The
// reading includes the band's offset (the external attenuation), so the
// level that matters for safety is reading − offset.
const (
	maxSafeInputDBm = 0.0
	warnInputDBm    = -10.0
	levelBarMinDBm  = -80.0
	levelBarMaxDBm  = 10.0
)

type levelState int

const (
	levelOK levelState = iota
	levelHigh
	levelOverload
)

// inputLevel returns the power at the meter's connector for a reading.
func inputLevel(r Reading) float64 {
	if r.OffsetKnown {
		return r.DBm - r.OffsetDB
	}
	return r.DBm
}

// classifyLevel grades a connector level against the safe ceiling.
func classifyLevel(inputDBm float64) levelState {
	switch {
	case inputDBm >= maxSafeInputDBm:
		return levelOverload
	case inputDBm >= warnInputDBm:
		return levelHigh
	}
	return levelOK
}

func (s levelState) color() color.NRGBA {
	switch s {
	case levelOverload:
		return colDanger
	case levelHigh:
		return colWarn
	}
	return colOK
}

// levelFrac maps a dBm value onto the 0..1 span of the level bar.
func levelFrac(dbm float64) float64 {
	f := (dbm - levelBarMinDBm) / (levelBarMaxDBm - levelBarMinDBm)
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}

// levelBar shows how close the connector level is to the damage
// threshold: a bar from −80 to +10 dBm with the caution and overload
// zones marked, plus a tick holding the highest level in the window.
func levelBar(gtx layout.Context, th *material.Theme, r Reading, live bool, peakInput float64, havePeak bool) layout.Dimensions {
	return panel(gtx, 12, func(gtx layout.Context) layout.Dimensions {
		w := gtx.Constraints.Max.X
		headH := gtx.Dp(16)
		barH := gtx.Dp(8)
		gap := gtx.Dp(6)
		scaleH := gtx.Dp(14)
		size := image.Pt(w, headH+gap+barH+gap/2+scaleH)

		in := inputLevel(r)
		st := classifyLevel(in)

		textAt(gtx, caption(th, "Input level at connector"), image.Pt(0, 0), 0, 0)
		if live {
			var msg string
			switch st {
			case levelOverload:
				msg = fmt.Sprintf("%+.1f dBm  ·  OVERLOAD — disconnect or add attenuation", in)
			case levelHigh:
				msg = fmt.Sprintf("%+.1f dBm  ·  only %.1f dB below the %+.0f dBm limit", in, maxSafeInputDBm-in, maxSafeInputDBm)
			default:
				msg = fmt.Sprintf("%+.1f dBm  ·  %.1f dB headroom", in, maxSafeInputDBm-in)
			}
			col := colTextDim
			if st != levelOK {
				col = st.color()
			}
			textAt(gtx, mono(th, minus(msg), 11, col), image.Pt(w, 0), 1, 0)
		}

		y0 := headH + gap
		x := func(dbm float64) int { return int(levelFrac(dbm) * float64(w)) }
		// Track, tinted by zone.
		fill(gtx, colLine, image.Rect(0, y0, x(warnInputDBm), y0+barH))
		fill(gtx, rgb(0x4a3214), image.Rect(x(warnInputDBm), y0, x(maxSafeInputDBm), y0+barH))
		fill(gtx, rgb(0x4d1c1e), image.Rect(x(maxSafeInputDBm), y0, w, y0+barH))
		if live {
			// Fill, coloured zone by zone up to the current level.
			xv := x(in)
			fill(gtx, colOK, image.Rect(0, y0, min(xv, x(warnInputDBm)), y0+barH))
			if xv > x(warnInputDBm) {
				fill(gtx, colWarn, image.Rect(x(warnInputDBm), y0, min(xv, x(maxSafeInputDBm)), y0+barH))
			}
			if xv > x(maxSafeInputDBm) {
				fill(gtx, colDanger, image.Rect(x(maxSafeInputDBm), y0, xv, y0+barH))
			}
			if havePeak {
				xp := min(x(peakInput), w-2)
				fill(gtx, colText, image.Rect(xp, y0-2, xp+2, y0+barH+2))
			}
		}
		// Scale.
		ys := y0 + barH + gap/2
		for dbm := levelBarMinDBm; dbm <= levelBarMaxDBm; dbm += 10 {
			xt := min(x(dbm), w-1)
			fill(gtx, colLineHi, image.Rect(xt, ys, xt+1, ys+gtx.Dp(3)))
			if int(dbm)%20 != 0 {
				continue
			}
			ax := float32(0.5)
			if dbm == levelBarMinDBm {
				ax = 0
			}
			col := colTextMute
			if dbm == maxSafeInputDBm {
				col = colDanger
			}
			textAt(gtx, mono(th, minus(fmt.Sprintf("%.0f", dbm)), 9, col), image.Pt(xt, ys+gtx.Dp(3)), ax, 0)
		}
		textAt(gtx, sans(th, "dBm", 9, colTextMute), image.Pt(w, ys+gtx.Dp(3)), 1, 0)
		return layout.Dimensions{Size: size}
	})
}
