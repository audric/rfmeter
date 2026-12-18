// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	_ "embed"
	"image"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/font/opentype"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// The whole front panel draws from this one palette: a near-black
// chassis, hairline rules, a single yellow trace/selection accent, and
// three status colours that are used for status only.
var (
	colBg      = rgb(0x0a0c0f) // window chassis
	colPanel   = rgb(0x111418) // raised panels, side column, bars
	colPanelHi = rgb(0x191d23) // buttons, modal cards
	colHover   = rgb(0x222730)
	colScreen  = rgb(0x06070a) // plot canvases
	colLine    = rgb(0x242930) // hairlines
	colLineHi  = rgb(0x3a414c) // control outlines
	colGrid    = rgb(0x1a1e25) // graticule

	colText     = rgb(0xdfe3e8)
	colTextDim  = rgb(0x97a0ab)
	colTextMute = rgb(0x5f6873)

	colAccent    = rgb(0xf2c94c) // trace + selection
	colAccentDim = rgb(0x8f7a3a) // distribution bars
	colSelBg     = rgb(0x25221a) // selected cell tint

	colOK     = rgb(0x35c27c)
	colWarn   = rgb(0xf08c2e)
	colDanger = rgb(0xef4b4b)
)

func rgb(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}
}

// mix blends a fraction t of a over b, giving an opaque colour.
func mix(a, b color.NRGBA, t float32) color.NRGBA {
	f := func(x, y uint8) uint8 { return uint8(float32(x)*t + float32(y)*(1-t)) }
	return color.NRGBA{R: f(a.R, b.R), G: f(a.G, b.G), B: f(a.B, b.B), A: 0xff}
}

func withAlpha(c color.NRGBA, a uint8) color.NRGBA {
	c.A = a
	return c
}

// monoFace is the typeface every number on the panel is set in, so
// digits stay put while the reading changes.
const monoFace = "JetBrains Mono"

//go:embed fonts/JetBrainsMonoNL-Regular.ttf
var monoRegularTTF []byte

//go:embed fonts/JetBrainsMonoNL-Medium.ttf
var monoMediumTTF []byte

// fontCollection is Go's sans family for labels plus JetBrains Mono for
// numbers. Everything is embedded: no system font is ever consulted, so
// the panel looks the same on Linux and Windows.
func fontCollection() []font.FontFace {
	coll := gofont.Collection()
	for _, f := range []struct {
		ttf    []byte
		weight font.Weight
	}{
		{monoRegularTTF, font.Normal},
		{monoMediumTTF, font.Medium},
	} {
		face, err := opentype.Parse(f.ttf)
		if err != nil {
			panic("ui: parse embedded font: " + err.Error())
		}
		coll = append(coll, font.FontFace{
			Font: font.Font{Typeface: monoFace, Weight: f.weight},
			Face: face,
		})
	}
	return coll
}

// newTheme returns the material theme carrying the panel's fonts and
// the colours the stock editor widget reads (caret, selection).
func newTheme() *material.Theme {
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(fontCollection()))
	th.Palette.Bg = colBg
	th.Palette.Fg = colText
	th.Palette.ContrastBg = withAlpha(colAccent, 0x60)
	th.Palette.ContrastFg = colText
	return th
}

// label is the panel's text primitive. It lays text out one word at a
// time, each word starting on a whole pixel. Gio paints a line in runs
// of 32 glyphs and places every run after the first at a fractional
// offset, which its renderer resamples: long lines came out crisp for
// the first 32 characters and visibly softer after. Word-sized runs are
// all crisp.
//
// MaxLines 1 keeps the text on one line, dropping words that do not
// fit; MaxLines 0 wraps.
type label struct{ material.LabelStyle }

// Layout draws the label and returns its size.
func (l label) Layout(gtx layout.Context) layout.Dimensions {
	cs := gtx.Constraints
	wgtx := gtx
	wgtx.Constraints = layout.Constraints{Max: image.Pt(1<<14, 1<<14)}
	word := l.LabelStyle
	word.MaxLines = 1
	measure := func(s string) (layout.Dimensions, op.CallOp) {
		word.Text = s
		m := op.Record(gtx.Ops)
		d := word.Layout(wgtx)
		return d, m.Stop()
	}
	space, _ := measure(" ")
	sp := space.Size.X
	if sp == 0 {
		sp = gtx.Sp(l.TextSize) / 3
	}
	var size image.Point
	x, y, baseline := 0, 0, 0
	for _, w := range strings.Fields(l.Text) {
		d, call := measure(w)
		if x > 0 && x+d.Size.X > cs.Max.X {
			if l.MaxLines == 1 {
				break
			}
			x, y = 0, size.Y
		}
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
		size.X = max(size.X, x+d.Size.X)
		size.Y = max(size.Y, y+d.Size.Y)
		baseline = d.Baseline
		x += d.Size.X + sp
	}
	if size.Y == 0 {
		size.Y, baseline = space.Size.Y, space.Baseline
	}
	return layout.Dimensions{Size: cs.Constrain(size), Baseline: baseline}
}

// sans returns a label in the UI typeface.
func sans(th *material.Theme, s string, size float32, col color.NRGBA) label {
	l := material.Label(th, unit.Sp(size), s)
	l.Color = col
	l.MaxLines = 1
	return label{l}
}

// sansM is sans in medium weight, for titles and button text.
func sansM(th *material.Theme, s string, size float32, col color.NRGBA) label {
	l := sans(th, s, size, col)
	l.Font.Weight = font.Medium
	return l
}

// caption is the small upper-case heading that names a panel or field.
func caption(th *material.Theme, s string) label {
	return sansM(th, strings.ToUpper(s), 10, colTextMute)
}

// mono returns a label in the numeric typeface.
func mono(th *material.Theme, s string, size float32, col color.NRGBA) label {
	l := sans(th, s, size, col)
	l.Font.Typeface = monoFace
	return l
}

// monoM is mono in medium weight.
func monoM(th *material.Theme, s string, size float32, col color.NRGBA) label {
	l := mono(th, s, size, col)
	l.Font.Weight = font.Medium
	return l
}

// minus swaps the ASCII hyphen for a true minus sign, which is as wide
// as a plus and so keeps signed numbers aligned.
func minus(s string) string { return strings.ReplaceAll(s, "-", "−") }

func fill(gtx layout.Context, col color.NRGBA, r image.Rectangle) {
	if r.Empty() {
		return
	}
	paint.FillShape(gtx.Ops, col, clip.Rect(r).Op())
}

// fillR fills a rounded rectangle.
func fillR(gtx layout.Context, col color.NRGBA, r image.Rectangle, radius int) {
	if r.Empty() {
		return
	}
	paint.FillShape(gtx.Ops, col, clip.UniformRRect(r, radius).Op(gtx.Ops))
}

// drawBorder draws a 1-px border just inside r.
func drawBorder(gtx layout.Context, r image.Rectangle, col color.NRGBA) {
	fill(gtx, col, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+1))
	fill(gtx, col, image.Rect(r.Min.X, r.Max.Y-1, r.Max.X, r.Max.Y))
	fill(gtx, col, image.Rect(r.Min.X, r.Min.Y, r.Min.X+1, r.Max.Y))
	fill(gtx, col, image.Rect(r.Max.X-1, r.Min.Y, r.Max.X, r.Max.Y))
}

// boxed lays w out and paints a filled, outlined, slightly rounded box
// behind it.
func boxed(gtx layout.Context, bg, border color.NRGBA, w layout.Widget) layout.Dimensions {
	macro := op.Record(gtx.Ops)
	dims := w(gtx)
	call := macro.Stop()
	r := image.Rectangle{Max: dims.Size}
	rad := gtx.Dp(3)
	fillR(gtx, border, r, rad)
	fillR(gtx, bg, r.Inset(1), rad-1)
	call.Add(gtx.Ops)
	return dims
}

// panel is the standard raised surface: panel fill, hairline outline,
// and inner padding.
func panel(gtx layout.Context, pad unit.Dp, w layout.Widget) layout.Dimensions {
	return boxed(gtx, colPanel, colLine, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(pad).Layout(gtx, w)
	})
}

// textAt draws l so that the point (ax, ay) of its box — each a 0..1
// fraction — lands on pt. It returns the text size.
func textAt(gtx layout.Context, l label, pt image.Point, ax, ay float32) image.Point {
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<14, 1<<14)}
	macro := op.Record(gtx.Ops)
	dims := l.Layout(gtx)
	call := macro.Stop()
	off := image.Pt(pt.X-int(ax*float32(dims.Size.X)), pt.Y-int(ay*float32(dims.Size.Y)))
	st := op.Offset(off).Push(gtx.Ops)
	call.Add(gtx.Ops)
	st.Pop()
	return dims.Size
}

type btnKind int

const (
	btnNormal   btnKind = iota
	btnPrimary          // the one committing action in a group
	btnActive           // a toggle that is currently on
	btnDanger           // a toggle whose "on" state deserves attention
	btnDisabled         // drawn dimmed; caller ignores its clicks
)

// btnTextColor is the colour button content should use for kind.
func btnTextColor(kind btnKind) color.NRGBA {
	switch kind {
	case btnPrimary:
		return rgb(0x14120a)
	case btnActive:
		return colAccent
	case btnDanger:
		return colDanger
	case btnDisabled:
		return colTextMute
	}
	return colText
}

// button draws a flat instrument key of height h around content.
// It fills the available width when the caller sets Min.X.
func button(gtx layout.Context, c *widget.Clickable, kind btnKind, h unit.Dp, content layout.Widget) layout.Dimensions {
	return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		hp := gtx.Dp(h)
		gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = hp, hp
		bg, border := colPanelHi, colLineHi
		hot := kind != btnDisabled && (c.Hovered() || c.Pressed())
		switch kind {
		case btnPrimary:
			bg, border = colAccent, colAccent
			if hot {
				bg = rgb(0xffdc6b)
			}
		case btnActive:
			bg, border = colSelBg, colAccent
		case btnDanger:
			bg, border = rgb(0x2a1517), colDanger
		case btnDisabled:
			bg, border = colPanel, colLine
		default:
			if hot {
				bg = colHover
			}
		}
		return boxed(gtx, bg, border, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Center.Layout(gtx, content)
			})
		})
	})
}

// textButton is button with a plain text label.
func textButton(gtx layout.Context, th *material.Theme, c *widget.Clickable, kind btnKind, label string) layout.Dimensions {
	return button(gtx, c, kind, 30, sansM(th, label, 12, btnTextColor(kind)).Layout)
}

// keycap draws a small outlined key legend such as "F11".
func keycap(gtx layout.Context, th *material.Theme, key string) layout.Dimensions {
	return boxed(gtx, colBg, colLineHi, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 5, Right: 5, Top: 2, Bottom: 2}.Layout(gtx,
			mono(th, key, 10, colTextDim).Layout)
	})
}

// field draws a single-line numeric entry box with a trailing unit.
func field(gtx layout.Context, th *material.Theme, e *widget.Editor, hint, unitLabel string) layout.Dimensions {
	border := colLineHi
	if gtx.Focused(e) {
		border = colAccent
	}
	return boxed(gtx, colBg, border, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 8, Right: 8, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					ed := material.Editor(th, e, hint)
					ed.Font.Typeface = monoFace
					ed.TextSize = unit.Sp(13)
					ed.Color = colText
					ed.HintColor = colTextMute
					return ed.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Width: 6}.Layout),
				layout.Rigid(sans(th, unitLabel, 11, colTextMute).Layout),
			)
		})
	})
}

func vspace(dp unit.Dp) layout.FlexChild { return layout.Rigid(layout.Spacer{Height: dp}.Layout) }
func hspace(dp unit.Dp) layout.FlexChild { return layout.Rigid(layout.Spacer{Width: dp}.Layout) }
