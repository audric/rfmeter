// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// Menu is the status bar's dropdown (help, exit). It is drawn by
// Gio itself — Gio has no native OS menu bar — so it looks and behaves
// identically on Linux and Windows.
type Menu struct {
	OnAbout func()
	OnExit  func()

	open    bool
	menuBtn widget.Clickable
	scrim   widget.Clickable // full-window catcher to dismiss on outside click
	about   widget.Clickable
	exit    widget.Clickable
}

func (m *Menu) toggle() { m.open = !m.open }
func (m *Menu) close()  { m.open = false }

func (m *Menu) selectAbout() {
	m.open = false
	if m.OnAbout != nil {
		m.OnAbout()
	}
}

func (m *Menu) selectExit() {
	m.open = false
	if m.OnExit != nil {
		m.OnExit()
	}
}

// Button returns the "Menu" entry shown at the left of the status bar.
func (m *Menu) Button(th *material.Theme) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if m.menuBtn.Clicked(gtx) {
			m.toggle()
		}
		return m.menuBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			col := colTextDim
			if m.open || m.menuBtn.Hovered() {
				col = colText
			}
			h := gtx.Dp(statusBarHeight)
			gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
			return layout.Inset{Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, sansM(th, "Menu", 11, col).Layout)
			})
		})
	}
}

// Overlay draws the dropdown (and a dismiss scrim) on top of everything
// when the menu is open. Call it late in the frame, after the cockpit.
func (m *Menu) Overlay(gtx layout.Context, th *material.Theme) {
	if m.scrim.Clicked(gtx) {
		m.close()
	}
	if m.about.Clicked(gtx) {
		m.selectAbout()
	}
	if m.exit.Clicked(gtx) {
		m.selectExit()
	}
	if !m.open {
		return
	}
	// Transparent full-window catcher: a click anywhere outside the
	// dropdown items lands here and closes the menu.
	m.scrim.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
	// Dropdown anchored just below the bar, near the left edge.
	off := op.Offset(image.Pt(gtx.Dp(unit.Dp(8)), gtx.Dp(statusBarHeight))).Push(gtx.Ops)
	defer off.Pop()
	m.dropdown(gtx, th)
}

func (m *Menu) dropdown(gtx layout.Context, th *material.Theme) layout.Dimensions {
	w := gtx.Dp(unit.Dp(180))
	gtx.Constraints.Min = image.Pt(w, 0)
	gtx.Constraints.Max.X = w
	return boxed(gtx, colPanelHi, colLineHi, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(1).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(menuItem(th, &m.about, "Help and shortcuts")),
				layout.Rigid(menuItem(th, &m.exit, "Exit")),
			)
		})
	})
}

func menuItem(th *material.Theme, btn *widget.Clickable, label string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X // full-width hit target
			macro := op.Record(gtx.Ops)
			dims := layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 8}.Layout(gtx,
				sans(th, label, 12, colText).Layout)
			call := macro.Stop()
			if btn.Hovered() {
				fill(gtx, colHover, image.Rectangle{Max: dims.Size})
			}
			call.Add(gtx.Ops)
			return dims
		})
	}
}
