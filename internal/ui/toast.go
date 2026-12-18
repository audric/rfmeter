// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/widget/material"
)

// toastMsg is a transient status pill. A zero until means it stays
// visible indefinitely (e.g. while a snapshot is still rendering).
type toastMsg struct {
	text  string
	until time.Time
}

// toastText returns the message to show now, or ok=false if none.
func (a *App) toastText(now time.Time) (string, bool) {
	ts := a.toast.Load()
	if ts == nil {
		return "", false
	}
	if !ts.until.IsZero() && now.After(ts.until) {
		return "", false
	}
	return ts.text, true
}

// drawToast paints the current toast (if any) near the bottom-centre.
func (a *App) drawToast(gtx layout.Context, th *material.Theme) {
	text, ok := a.toastText(time.Now())
	if !ok {
		return
	}
	layout.S.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: softKeyBarHeight + 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return boxed(gtx, colPanelHi, colLineHi, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 14, Right: 14, Top: 9, Bottom: 9}.Layout(gtx,
					sansM(th, text, 12, colText).Layout)
			})
		})
	})
}
