// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// Modal holds the click targets every dialog shares.
type Modal struct {
	scrim widget.Clickable // outside the card: dismisses
	card  widget.Clickable // the card itself: swallows clicks
	close widget.Clickable
}

// Dismissed reports whether the user clicked outside the card or on its
// Close button since the last frame.
func (m *Modal) Dismissed(gtx layout.Context) bool {
	d := false
	for m.scrim.Clicked(gtx) {
		d = true
	}
	for m.close.Clicked(gtx) {
		d = true
	}
	for m.card.Clicked(gtx) {
	}
	return d
}

// Layout dims the panel behind and draws a titled card with body and a
// row of buttons: extra (optional) followed by Close.
func (m *Modal) Layout(gtx layout.Context, th *material.Theme, title string, body layout.Widget, extra layout.Widget) layout.Dimensions {
	size := gtx.Constraints.Max
	fill(gtx, withAlpha(rgb(0x000000), 0xb0), image.Rectangle{Max: size})
	m.scrim.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: size}
	})
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := min(gtx.Dp(460), size.X-gtx.Dp(32))
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		return m.card.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return boxed(gtx, colPanelHi, colLineHi, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(20).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(sansM(th, title, 15, colText).Layout),
						vspace(12),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							fill(gtx, colLineHi, image.Rect(0, 0, gtx.Constraints.Max.X, 1))
							return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 1)}
						}),
						vspace(14),
						layout.Rigid(body),
						vspace(18),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return layout.Flex{Spacing: layout.SpaceStart, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if extra == nil {
										return layout.Dimensions{}
									}
									gtx.Constraints.Min.X = 0
									return extra(gtx)
								}),
								hspace(8),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									gtx.Constraints.Min.X = gtx.Dp(84)
									return softKey(gtx, th, &m.close, btnNormal, "Esc", "Close")
								}),
							)
						}),
					)
				})
			})
		})
	})
}

var helpShortcuts = [][2]string{
	{"F3 – F10", "Select a band"},
	{"Space", "Hold or resume the trace and statistics"},
	{"F11", "Start or stop recording readings to a CSV file"},
	{"F12", "Save the current screen as a PNG image"},
	{"F2", "Attenuator calculator"},
	{"F1", "This help"},
	{"Esc", "Close a dialog or menu"},
}

const helpIntro = "Reads the USB RF Power Meter V3. The reading includes the selected " +
	"band's offset; the input level bar shows what actually reaches the " +
	"connector, which must stay below 0 dBm."

const helpCredit = "Audric IW1GEU — 2026"

// helpBody is the content of the help dialog.
func helpBody(th *material.Theme) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		rows := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := sans(th, helpIntro, 12, colTextDim)
				l.MaxLines = 0
				return l.Layout(gtx)
			}),
			vspace(14),
		}
		for _, sc := range helpShortcuts {
			sc := sc
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						w := gtx.Dp(84)
						gtx.Constraints.Min.X = 0
						d := keycap(gtx, th, sc[0])
						return layout.Dimensions{Size: image.Pt(w, d.Size.Y)}
					}),
					layout.Flexed(1, sans(th, sc[1], 12, colText).Layout),
				)
			}), vspace(7))
		}
		rows = append(rows, vspace(7), layout.Rigid(sans(th, helpCredit, 10.5, colTextMute).Layout))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
}
