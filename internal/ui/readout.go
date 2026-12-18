// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"fmt"
	"image"
	"math"

	"gioui.org/layout"
	"gioui.org/widget/material"

	"rfmeter/internal/state"
)

// Reading is the live numeric state shown by Readout.
type Reading struct {
	DBm    float64
	WattsW float64
	Valid  bool
	// Context fields for the status line.
	Page        byte // 'A'..'H'
	FreqMHz     int  // 0 if unknown
	OffsetDB    float64
	OffsetKnown bool
	Rate        Rate
}

// Readout is a stateless widget; its data lives in Reading.
type Readout struct {
	Th *material.Theme
}

// linearPower returns the reading in watts. The meter reports it with a
// resolution of 0.01 µW, which is too coarse below about 1 µW (it sends
// zero under −50 dBm), so there it is derived from the dBm value.
func linearPower(r Reading) float64 {
	if r.WattsW >= 1e-6 {
		return r.WattsW
	}
	return math.Pow(10, r.DBm/10) / 1000
}

// formatPower picks pW/nW/uW/mW/W based on magnitude.
func formatPower(w float64) string {
	if w <= 0 || math.IsNaN(w) {
		return "— W"
	}
	switch {
	case w < 0.99995e-9:
		return fmt.Sprintf("%.2f pW", w*1e12)
	case w < 0.99995e-6:
		return fmt.Sprintf("%.2f nW", w*1e9)
	case w < 0.99995e-3:
		return fmt.Sprintf("%.2f µW", w*1e6)
	case w < 0.99995:
		return fmt.Sprintf("%.2f mW", w*1e3)
	default:
		return fmt.Sprintf("%.2f W", w)
	}
}

// bandLabel names a band by what the user set it to: its frequency.
func bandLabel(freqMHz int) string {
	if freqMHz <= 0 {
		return "unset"
	}
	return fmt.Sprintf("%d MHz", freqMHz)
}

// Layout draws the measurement panel: the reading, its linear
// equivalent, and the statistics of the visible window. live is false
// when no meter is delivering data, in which case the digits are blanked
// rather than left showing a stale value.
func (rd *Readout) Layout(gtx layout.Context, r Reading, live bool, st state.Stats, windowS float64) layout.Dimensions {
	th := rd.Th
	live = live && r.Valid
	value, linear, valCol := "−−.−", "no reading", colTextMute
	if live {
		value = minus(fmt.Sprintf("%+.1f", r.DBm))
		linear = formatPower(linearPower(r))
		valCol = colText
		if classifyLevel(inputLevel(r)) == levelOverload {
			valCol = colDanger
		}
	}
	ctx := "Band " + bandLabel(r.FreqMHz)
	if r.OffsetKnown {
		ctx += minus(fmt.Sprintf("  ·  offset %+.1f dB", r.OffsetDB))
	}
	return panel(gtx, 16, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.End}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(caption(th, "Power").Layout),
							hspace(12),
							layout.Rigid(sans(th, ctx, 11, colTextDim).Layout),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(monoM(th, value, 58, valCol).Layout),
							hspace(10),
							layout.Rigid(sans(th, "dBm", 20, colTextDim).Layout),
						)
					}),
					layout.Rigid(mono(th, linear, 16, colTextDim).Layout),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return rd.stats(gtx, st, windowS)
			}),
		)
	})
}

// stats draws the 2×2 block of window statistics.
func (rd *Readout) stats(gtx layout.Context, st state.Stats, windowS float64) layout.Dimensions {
	th := rd.Th
	val := func(v float64, signed bool) string {
		if st.N == 0 {
			return "—"
		}
		if signed {
			return minus(fmt.Sprintf("%+.1f", v))
		}
		return fmt.Sprintf("%.1f", v)
	}
	tile := func(name, value, unitLabel string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			w := gtx.Dp(112)
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
			dims := layout.Inset{Left: 12, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(caption(th, name).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(mono(th, value, 16, colText).Layout),
							hspace(4),
							layout.Rigid(sans(th, unitLabel, 10, colTextMute).Layout),
						)
					}),
				)
			})
			fill(gtx, colLine, image.Rect(0, 0, 1, dims.Size.Y))
			return dims
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12}.Layout(gtx,
				caption(th, fmt.Sprintf("Last %.0f s  ·  %d samples", windowS, st.N)).Layout)
		}),
		vspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				tile("Min", val(st.MinDBm, true), "dBm"),
				tile("Max", val(st.MaxDBm, true), "dBm"),
			)
		}),
		vspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				tile("Average", val(st.MeanDBm, true), "dBm"),
				tile("Span", val(st.MaxDBm-st.MinDBm, false), "dB"),
			)
		}),
	)
}
