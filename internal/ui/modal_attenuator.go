// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"fmt"
	"strconv"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// Attenuator holds the persistent state of the F2 modal.
type Attenuator struct {
	Th       *material.Theme
	SignalIn widget.Editor
	MaxIn    widget.Editor
	MarginIn widget.Editor
	ApplyBtn widget.Clickable
	// Focus asks for the caret to be put in the first box on the next
	// frame; set when the dialog opens.
	Focus   bool
	OnApply func(attenuationDB float64)
}

// NewAttenuator returns a modal with defaults: max=0, margin=6.
func NewAttenuator(th *material.Theme) *Attenuator {
	a := &Attenuator{Th: th}
	a.SignalIn.SingleLine = true
	a.SignalIn.Filter = "0123456789+-."
	a.MaxIn.SingleLine = true
	a.MaxIn.Filter = "0123456789+-."
	a.MaxIn.SetText("0")
	a.MarginIn.SingleLine = true
	a.MarginIn.Filter = "0123456789."
	a.MarginIn.SetText("6")
	return a
}

// Compute returns (required-dB, applicable, message).
func (a *Attenuator) Compute() (recommended float64, ok bool, msg string) {
	sig, err1 := strconv.ParseFloat(a.SignalIn.Text(), 64)
	mx, err2 := strconv.ParseFloat(a.MaxIn.Text(), 64)
	mg, err3 := strconv.ParseFloat(a.MarginIn.Text(), 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, false, "Enter the expected source power."
	}
	req := sig - mx + mg
	if req <= 0 {
		return req, false, fmt.Sprintf("No attenuator needed: the source is already %.1f dB under the limit with margin.", -req)
	}
	return req, true, fmt.Sprintf("Use at least %.1f dB of attenuation. The meter then sees about %.1f dBm.", req, sig-req)
}

// Body returns the dialog content and its Apply button. bandName labels
// the button with the band the offset would be written to.
func (a *Attenuator) Body(gtx layout.Context, bandName string) (body, apply layout.Widget) {
	if a.Focus {
		a.Focus = false
		gtx.Execute(key.FocusCmd{Tag: &a.SignalIn})
	}
	rec, ok, msg := a.Compute()
	for a.ApplyBtn.Clicked(gtx) {
		if ok && a.OnApply != nil {
			a.OnApply(rec)
		}
	}
	th := a.Th
	body = func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := sans(th, "Works out how much attenuation to put in line so the source cannot damage the meter.", 12, colTextDim)
				l.MaxLines = 0
				return l.Layout(gtx)
			}),
			vspace(14),
			layout.Rigid(a.row("Expected source power", &a.SignalIn, "dBm")),
			vspace(8),
			layout.Rigid(a.row("Meter maximum safe input", &a.MaxIn, "dBm")),
			vspace(8),
			layout.Rigid(a.row("Safety margin", &a.MarginIn, "dB")),
			vspace(14),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				col := colTextDim
				if ok {
					col = colAccent
				}
				l := sansM(th, minus(msg), 12.5, col)
				l.MaxLines = 0
				return l.Layout(gtx)
			}),
		)
	}
	apply = func(gtx layout.Context) layout.Dimensions {
		kind := btnDisabled
		if ok {
			kind = btnPrimary
		}
		return textButton(gtx, th, &a.ApplyBtn, kind, "Set as offset for "+bandName)
	}
	return body, apply
}

func (a *Attenuator) row(label string, e *widget.Editor, unitLabel string) layout.Widget {
	e.MaxLen = 6 // e.g. "-50.0"
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, sans(a.Th, label, 12, colText).Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				w := gtx.Dp(120)
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
				return field(gtx, a.Th, e, "0", unitLabel)
			}),
		)
	}
}
