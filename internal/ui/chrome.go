// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// statusBarHeight is the fixed height of the top strip.
const statusBarHeight = unit.Dp(34)

// tag draws a small outlined status flag such as HOLD or OVERLOAD.
func tag(gtx layout.Context, th *material.Theme, s string, col color.NRGBA) layout.Dimensions {
	return boxed(gtx, mix(col, colPanel, 0.16), col, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 7, Right: 7, Top: 2, Bottom: 2}.Layout(gtx,
			sansM(th, s, 10, col).Layout)
	})
}

// barRow lays w out vertically centred in a strip of height h. (A Flex
// would pass the strip's minimum height down to every child, pinning
// text to the top.)
func barRow(gtx layout.Context, h int, w layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = 0, h
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	call := macro.Stop()
	st := op.Offset(image.Pt(0, (h-dims.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	st.Pop()
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
}

// statusBar draws the top strip: menu, instrument name, connection
// state on the left, and whatever flags are currently raised on the
// right.
func (a *App) statusBar(gtx layout.Context) layout.Dimensions {
	th := a.Theme
	h := gtx.Dp(statusBarHeight)
	w := gtx.Constraints.Max.X
	fill(gtx, colPanel, image.Rect(0, 0, w, h))
	fill(gtx, colLine, image.Rect(0, h-1, w, h))

	c := a.Controls
	ledCol, state := colDanger, "NO DEVICE"
	if c.Connected {
		ledCol, state = colOK, "CONNECTED"
	}
	flags := []layout.FlexChild{}
	flag := func(s string, col color.NRGBA) {
		flags = append(flags,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return tag(gtx, th, s, col) }),
			hspace(8))
	}
	if a.live() {
		switch classifyLevel(inputLevel(a.Read)) {
		case levelOverload:
			flag("OVERLOAD", colDanger)
		case levelHigh:
			flag("HIGH LEVEL", colWarn)
		}
	}
	if a.Plot.Paused {
		flag("HOLD", colAccent)
	}
	if c.LogActive {
		flag(fmt.Sprintf("REC  %d", c.LogRows), colDanger)
	}

	children := []layout.FlexChild{
		layout.Rigid(a.Menu.Button(th)),
		hspace(4),
		layout.Rigid(sansM(th, "RF POWER METER", 11, colText).Layout),
		hspace(18),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d := gtx.Dp(8)
			fillR(gtx, ledCol, image.Rect(0, 0, d, d), d/2)
			return layout.Dimensions{Size: image.Pt(d, d)}
		}),
		hspace(7),
		layout.Rigid(sansM(th, state, 10, colTextDim).Layout),
		hspace(10),
		layout.Flexed(1, mono(th, c.PortLabel, 10.5, colTextMute).Layout),
	}
	children = append(children, flags...)
	children = append(children, hspace(4))
	return barRow(gtx, h, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

// SoftKeys is the bottom key bar. Every keyboard action of the
// instrument is also a labelled key here, so nothing is reachable only
// by knowing a shortcut.
type SoftKeys struct {
	Help, Atten, Hold, Log, Snap widget.Clickable
}

const softKeyBarHeight = unit.Dp(44)

func softKey(gtx layout.Context, th *material.Theme, c *widget.Clickable, kind btnKind, key, label string) layout.Dimensions {
	return button(gtx, c, kind, 30, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return keycap(gtx, th, key) }),
			hspace(8),
			layout.Rigid(sansM(th, label, 12, btnTextColor(kind)).Layout),
		)
	})
}

// softKeyBar draws the bottom key bar.
func (a *App) softKeyBar(gtx layout.Context) layout.Dimensions {
	th := a.Theme
	k := &a.Soft
	h := gtx.Dp(softKeyBarHeight)
	w := gtx.Constraints.Max.X
	fill(gtx, colPanel, image.Rect(0, 0, w, h))
	fill(gtx, colLine, image.Rect(0, 0, w, 1))

	holdKind, holdLabel := btnNormal, "Hold"
	if a.Plot.Paused {
		holdKind, holdLabel = btnActive, "Resume"
	}
	logKind, logLabel := btnNormal, "Record CSV"
	note := ""
	if a.Controls.LogActive {
		logKind, logLabel = btnDanger, "Stop recording"
		note = "Recording to " + filepath.Base(a.Controls.LogPath)
	}
	key := func(c *widget.Clickable, kind btnKind, keyName, label string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return softKey(gtx, th, c, kind, keyName, label)
		})
	}
	return barRow(gtx, h, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			hspace(12),
			key(&k.Hold, holdKind, "Space", holdLabel),
			hspace(8),
			key(&k.Log, logKind, "F11", logLabel),
			hspace(8),
			key(&k.Snap, btnNormal, "F12", "Save image"),
			hspace(8),
			key(&k.Atten, btnNormal, "F2", "Attenuator"),
			hspace(12),
			layout.Flexed(1, mono(th, note, 10.5, colTextMute).Layout),
			key(&k.Help, btnNormal, "F1", "Help"),
			hspace(12),
		)
	})
}
