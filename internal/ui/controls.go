// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"fmt"
	"image"
	"math"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// Rate is the meter sample-rate setting.
type Rate int

const (
	RateS0 Rate = iota // slow
	RateS1             // medium (default)
	RateS2             // fast
)

// Label is the plain-language name of the rate.
func (r Rate) Label() string {
	return [...]string{"Slow", "Medium", "Fast"}[r]
}

// Command returns the wire string for the rate ("S0"/"S1"/"S2").
func (r Rate) Command() string {
	return [...]string{"S0", "S1", "S2"}[r]
}

// Controls holds the persistent state of the side panel: band
// selection, the selected band's settings, and the sample rate.
type Controls struct {
	Th *material.Theme

	PageBtns    [8]widget.Clickable
	Selected    byte       // 'A'..'H'
	PageFreqs   [8]int     // saved freq MHz per band; 0 = unknown
	PageOffsets [8]float64 // saved offset dB per band
	PageKnown   [8]bool    // whether the corresponding band's config is known

	RateBtns [3]widget.Clickable
	Rate     Rate

	FreqInput   widget.Editor
	OffsetInput widget.Editor
	ApplyBtn    widget.Clickable
	AttenBtn    widget.Clickable

	LogActive bool
	LogPath   string
	LogRows   int64

	Connected bool
	PortLabel string

	// What the two entry boxes were last filled from, so they are
	// refilled when the band or its stored settings change but never
	// while the user is merely typing.
	synced   bool
	syncSel  byte
	syncFreq int
	syncOff  float64

	// Callbacks set by App.
	OnPageSelect func(letter byte)
	OnRateSelect func(r Rate)
	OnApply      func(letter byte, freq int, offsetDB float64)
	OnAttenuator func()
}

// Factory-default band frequencies (from the meter's docs / observed Read reply).
var defaultBandFreqsMHz = [8]int{100, 200, 300, 400, 1000, 2000, 5000, 6000}

// sidePanelWidth is the fixed width of the controls column.
const sidePanelWidth = 280

// NewControls initialises Controls with default page A and rate S1.
func NewControls(th *material.Theme) *Controls {
	c := &Controls{Th: th, Selected: 'A', Rate: RateS1, PortLabel: "no device"}
	c.FreqInput.SingleLine = true
	c.FreqInput.Filter = "0123456789"
	c.FreqInput.MaxLen = 4
	c.OffsetInput.SingleLine = true
	c.OffsetInput.Filter = "0123456789+-."
	c.OffsetInput.MaxLen = 6
	for i, f := range defaultBandFreqsMHz {
		c.PageFreqs[i] = f
		c.PageOffsets[i] = 0.0
		c.PageKnown[i] = true
	}
	return c
}

func (c *Controls) selIndex() int {
	if c.Selected < 'A' || c.Selected > 'H' {
		return 0
	}
	return int(c.Selected - 'A')
}

// syncInputs fills the entry boxes with the selected band's stored
// settings whenever those change underneath them.
func (c *Controls) syncInputs() {
	i := c.selIndex()
	freq, off := c.PageFreqs[i], c.PageOffsets[i]
	if c.synced && c.syncSel == c.Selected && c.syncFreq == freq && c.syncOff == off {
		return
	}
	c.synced, c.syncSel, c.syncFreq, c.syncOff = true, c.Selected, freq, off
	if freq > 0 {
		c.FreqInput.SetText(fmt.Sprintf("%d", freq))
	} else {
		c.FreqInput.SetText("")
	}
	c.OffsetInput.SetText(fmt.Sprintf("%+.1f", off))
}

// pending parses the entry boxes. ok is false if they do not hold a
// setting the meter accepts; dirty is true if they differ from what is
// stored for the selected band.
func (c *Controls) pending() (freq int, off float64, ok, dirty bool) {
	freq, errF := parseInt(c.FreqInput.Text())
	off, errO := parseFloat(c.OffsetInput.Text())
	ok = errF == nil && errO == nil && freq >= 1 && freq <= 9999 && math.Abs(off) <= 99.9
	i := c.selIndex()
	dirty = freq != c.PageFreqs[i] || math.Abs(off-c.PageOffsets[i]) > 0.049
	return freq, off, ok, dirty
}

// Layout draws the side panel and dispatches its click events.
func (c *Controls) Layout(gtx layout.Context) layout.Dimensions {
	for i := range c.PageBtns {
		for c.PageBtns[i].Clicked(gtx) {
			c.Selected = 'A' + byte(i)
			if c.OnPageSelect != nil {
				c.OnPageSelect(c.Selected)
			}
		}
	}
	for i := range c.RateBtns {
		for c.RateBtns[i].Clicked(gtx) {
			c.Rate = Rate(i)
			if c.OnRateSelect != nil {
				c.OnRateSelect(c.Rate)
			}
		}
	}
	c.syncInputs()
	freq, off, ok, dirty := c.pending()
	for c.ApplyBtn.Clicked(gtx) {
		if ok && dirty && c.OnApply != nil {
			c.OnApply(c.Selected, freq, off)
		}
	}
	for c.AttenBtn.Clicked(gtx) {
		if c.OnAttenuator != nil {
			c.OnAttenuator()
		}
	}

	th := c.Th
	size := gtx.Constraints.Max
	fill(gtx, colPanel, image.Rectangle{Max: size})
	fill(gtx, colLine, image.Rect(0, 0, 1, size.Y))
	gtx.Constraints.Min = image.Pt(size.X, 0)
	layout.UniformInset(14).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(c.heading("Band", "F3 – F10")),
			vspace(8),
			layout.Rigid(c.bandGrid),
			vspace(20),

			layout.Rigid(c.heading("Settings for "+bandLabel(c.PageFreqs[c.selIndex()]), "")),
			vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx,
					layout.Flexed(1, c.labeledField("Frequency", &c.FreqInput, "MHz")),
					hspace(8),
					layout.Flexed(1, c.labeledField("Offset", &c.OffsetInput, "dB")),
				)
			}),
			vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := sans(th, "Offset is the attenuation in line with the input. The meter adds it to the reading.", 10.5, colTextMute)
				l.MaxLines = 3
				return l.Layout(gtx)
			}),
			vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				kind := btnDisabled
				if ok && dirty {
					kind = btnPrimary
				}
				return layout.Flex{}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return textButton(gtx, th, &c.ApplyBtn, kind, "Apply")
					}),
					hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return textButton(gtx, th, &c.AttenBtn, btnNormal, "Attenuator…")
					}),
				)
			}),
			vspace(20),

			layout.Rigid(c.heading("Sample rate", "")),
			vspace(8),
			layout.Rigid(c.rateRow),
		)
	})
	return layout.Dimensions{Size: size}
}

// heading draws a section caption with an optional right-aligned note.
func (c *Controls) heading(title, note string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, caption(c.Th, title).Layout),
			layout.Rigid(mono(c.Th, note, 9.5, colTextMute).Layout),
		)
	}
}

func (c *Controls) labeledField(label string, e *widget.Editor, unitLabel string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(sans(c.Th, label, 11, colTextDim).Layout),
			vspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return field(gtx, c.Th, e, "", unitLabel)
			}),
		)
	}
}

// bandGrid draws the eight bands as a 2×4 grid of cells.
func (c *Controls) bandGrid(gtx layout.Context) layout.Dimensions {
	row := func(i int) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(1, c.bandCell(i)),
				hspace(6),
				layout.Flexed(1, c.bandCell(i+1)),
			)
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		row(0), vspace(6), row(2), vspace(6), row(4), vspace(6), row(6))
}

// bandCell draws one band: its frequency, its offset, and the function
// key that selects it.
func (c *Controls) bandCell(i int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		th := c.Th
		b := &c.PageBtns[i]
		selected := c.selIndex() == i
		return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			bg, border, freqCol := colPanelHi, colLine, colText
			switch {
			case selected:
				bg, border, freqCol = colSelBg, colAccent, colAccent
			case b.Hovered():
				bg, border = colHover, colLineHi
			}
			freq, off := "—", "not read yet"
			if c.PageKnown[i] {
				freq = fmt.Sprintf("%d", c.PageFreqs[i])
				off = minus(fmt.Sprintf("%+.1f dB", c.PageOffsets[i]))
			}
			macro := op.Record(gtx.Ops)
			dims := boxed(gtx, bg, border, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 10, Right: 8, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
								layout.Rigid(monoM(th, freq, 15, freqCol).Layout),
								hspace(4),
								layout.Flexed(1, sans(th, "MHz", 10, colTextMute).Layout),
								layout.Rigid(mono(th, fmt.Sprintf("F%d", i+3), 9.5, colTextMute).Layout),
							)
						}),
						layout.Rigid(mono(th, off, 10.5, colTextDim).Layout),
					)
				})
			})
			call := macro.Stop()
			call.Add(gtx.Ops)
			if selected {
				fill(gtx, colAccent, image.Rect(0, 0, gtx.Dp(3), dims.Size.Y))
			}
			return dims
		})
	}
}

// rateRow draws the sample rate as a three-way segmented switch.
func (c *Controls) rateRow(gtx layout.Context) layout.Dimensions {
	seg := func(r Rate) layout.FlexChild {
		return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			kind := btnNormal
			if r == c.Rate {
				kind = btnActive
			}
			return textButton(gtx, c.Th, &c.RateBtns[r], kind, r.Label())
		})
	}
	return layout.Flex{}.Layout(gtx, seg(RateS0), hspace(6), seg(RateS1), hspace(6), seg(RateS2))
}

// parseInt and parseFloat read the numeric entry boxes.
func parseInt(s string) (int, error) {
	var n int
	_, err := fmt.Sscanf(s, "%d", &n)
	return n, err
}

func parseFloat(s string) (float64, error) {
	var f float64
	_, err := fmt.Sscanf(s, "%f", &f)
	return f, err
}
