// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"image"
	"log"
	"math"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"rfmeter/internal/meter"
	"rfmeter/internal/state"
)

// App is the root UI controller.
type App struct {
	Theme          *material.Theme
	Read           Reading
	Plot           *Plot
	Controls       *Controls
	Keys           *KeyHandler
	Attenuator     *Attenuator
	Menu           *Menu
	Soft           SoftKeys
	Dialog         Modal
	ShowHelp       bool
	ShowAttenuator bool
	// FrameSource returns frames for the plot. Set by Controller; defaults to fakeFrames.
	FrameSource func() []meter.Frame
	fakeFrames  []meter.Frame
	// held is the frozen copy of the window shown while on hold.
	held []meter.Frame

	// snapshotWriter renders+encodes the PNG. Indirected for testing;
	// defaults to Snapshot.
	snapshotWriter func(dir string, d SnapshotData) (string, error)
	// snapshotBusy is true while a snapshot is rendering off-thread, so
	// repeated F12 presses are ignored rather than piling up goroutines.
	snapshotBusy atomic.Bool
	// toast holds a transient on-screen status message (e.g. snapshot
	// progress). Read on the UI goroutine, written from the writer goroutine.
	toast atomic.Pointer[toastMsg]
}

// New returns an App with default theme and synthetic demo data.
func New() *App {
	th := newTheme()
	a := &App{
		Theme:          th,
		Read:           Reading{DBm: -42.3, WattsW: 5.9e-8, Valid: true},
		Plot:           NewPlot(),
		Controls:       NewControls(th),
		snapshotWriter: Snapshot,
	}
	now := time.Now()
	for i := 0; i < 600; i++ {
		dbm := -45 + 3*math.Sin(float64(i)/15)
		a.fakeFrames = append(a.fakeFrames, meter.Frame{
			T:   now.Add(time.Duration(i-600) * 100 * time.Millisecond),
			DBm: dbm,
		})
	}
	// Default debug callbacks; real wiring replaces these in Controller (task 19).
	a.Controls.OnPageSelect = func(letter byte) { log.Printf("page select: %c", letter) }
	a.Controls.OnRateSelect = func(r Rate) { log.Printf("rate select: %s", r.Command()) }
	a.Controls.OnApply = func(letter byte, freq int, off float64) {
		log.Printf("apply: %s", meter.BuildSetPageCmd(letter, freq, off))
	}
	a.Controls.OnAttenuator = a.openAttenuator

	a.FrameSource = func() []meter.Frame { return a.fakeFrames }
	// OnExit is wired in Run, where the window handle is available.
	a.Menu = &Menu{OnAbout: func() { a.ShowHelp = true }}
	a.Attenuator = NewAttenuator(th)
	a.Attenuator.OnApply = func(rec float64) {
		freq := a.Controls.PageFreqs[a.Controls.selIndex()]
		cmd := meter.BuildSetPageCmd(a.Controls.Selected, freq, rec)
		log.Printf("attenuator apply: %.1f dB → page %c (cmd %s)", rec, a.Controls.Selected, cmd)
		a.ShowAttenuator = false
	}
	a.Keys = &KeyHandler{
		OnHelp:       func() { a.ShowHelp = true },
		OnAttenuator: a.openAttenuator,
		OnSelectPage: func(l byte) { a.Controls.Selected = l; log.Printf("F: page %c", l) },
		OnToggleLog:  func() { log.Printf("F11: toggle log") },
		OnSnapshot:   a.snapshot,
		OnEscape: func() {
			a.ShowHelp = false
			a.ShowAttenuator = false
			a.Menu.close()
		},
		OnSpace: a.toggleHold,
	}
	return a
}

// openAttenuator shows the attenuator calculator, ready for typing.
func (a *App) openAttenuator() {
	a.ShowAttenuator, a.ShowHelp = true, false
	a.Attenuator.Focus = true
}

// acceptsKey filters the global shortcuts by context: while a dialog is
// open only Esc acts, and Space does not toggle hold while the caret is
// in an entry box.
func (a *App) acceptsKey(gtx layout.Context, ke key.Event) bool {
	if a.ShowHelp || a.ShowAttenuator {
		return ke.Name == key.NameEscape
	}
	if ke.Name == key.NameSpace {
		return !gtx.Focused(&a.Controls.FreqInput) && !gtx.Focused(&a.Controls.OffsetInput)
	}
	return true
}

// toggleHold freezes or releases the trace, distribution and statistics.
// The big reading and the input level bar stay live throughout: they are
// what warns of an overload.
func (a *App) toggleHold() {
	if a.Plot.Paused {
		a.Plot.Paused, a.held = false, nil
		return
	}
	a.held = a.FrameSource()
	a.Plot.Paused = true
}

// viewFrames returns the frames the panel should show this frame.
func (a *App) viewFrames() []meter.Frame {
	if a.Plot.Paused {
		return a.held
	}
	return a.FrameSource()
}

// live reports whether a meter is delivering readings right now.
func (a *App) live() bool { return a.Controls.Connected && a.Read.Valid }

// idleMessage explains an empty trace.
func (a *App) idleMessage() string {
	if a.Controls.Connected {
		return "Waiting for readings…"
	}
	return "No meter connected. Plug in the USB RF power meter."
}

// handleKeys dispatches the on-screen keys and dialog dismissal.
func (a *App) handleKeys(gtx layout.Context) {
	for a.Soft.Help.Clicked(gtx) {
		a.ShowHelp = true
	}
	for a.Soft.Atten.Clicked(gtx) {
		a.openAttenuator()
	}
	for a.Soft.Hold.Clicked(gtx) {
		a.Keys.OnSpace()
	}
	for a.Soft.Log.Clicked(gtx) {
		a.Keys.OnToggleLog()
	}
	for a.Soft.Snap.Clicked(gtx) {
		a.Keys.OnSnapshot()
	}
	if a.Dialog.Dismissed(gtx) {
		a.ShowHelp, a.ShowAttenuator = false, false
	}
}

// layoutPanel draws the whole front panel for one frame.
func (a *App) layoutPanel(gtx layout.Context) {
	a.handleKeys(gtx)
	th := a.Theme
	frames := a.viewFrames()
	st := state.ComputeStats(frames)
	live := a.live()
	fill(gtx, colBg, image.Rectangle{Max: gtx.Constraints.Max})
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(a.statusBar),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X = gtx.Constraints.Max.X
								return (&Readout{Th: th}).Layout(gtx, a.Read, live, st, a.Plot.WindowSec)
							}),
							vspace(10),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								peak := st.MaxDBm
								if a.Read.OffsetKnown {
									peak -= a.Read.OffsetDB
								}
								return levelBar(gtx, th, a.Read, live, peak, st.N > 0)
							}),
							vspace(10),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								return a.Plot.Layout(gtx, th, frames, st, a.idleMessage())
							}),
						)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					w := gtx.Dp(sidePanelWidth)
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
					return a.Controls.Layout(gtx)
				}),
			)
		}),
		layout.Rigid(a.softKeyBar),
	)
	switch {
	case a.ShowHelp:
		a.Dialog.Layout(gtx, th, "Help and shortcuts", helpBody(th), nil)
	case a.ShowAttenuator:
		band := bandLabel(a.Controls.PageFreqs[a.Controls.selIndex()])
		body, apply := a.Attenuator.Body(gtx, band)
		a.Dialog.Layout(gtx, th, "Attenuator calculator", body, apply)
	}
	a.Menu.Overlay(gtx, th)
	a.drawToast(gtx, th)
}

// snapshot captures the current cockpit state and renders the PNG on a
// background goroutine. F12 runs on the Gio event-loop goroutine, and a
// full 1920x1080 render + PNG encode + file write takes long enough
// (notably on Windows) to freeze the window if done inline. We capture
// the inputs synchronously here, then hand off to a goroutine. Overlapping
// presses are ignored while one render is in flight. On hold, the image
// shows the held window, as the screen does.
func (a *App) snapshot() {
	if !a.snapshotBusy.CompareAndSwap(false, true) {
		return
	}
	cwd, _ := os.Getwd()
	frames := a.viewFrames()
	d := SnapshotData{
		Reading: a.Read,
		Frames:  frames,
		Stats:   state.ComputeStats(frames),
		WindowS: a.Plot.WindowSec,
		Page:    a.Controls.Selected,
	}
	a.toast.Store(&toastMsg{text: "Saving snapshot…"})
	go func() {
		defer a.snapshotBusy.Store(false)
		path, err := a.snapshotWriter(cwd, d)
		if err != nil {
			log.Printf("snapshot: %v", err)
			a.toast.Store(&toastMsg{text: "Snapshot failed", until: time.Now().Add(4 * time.Second)})
			return
		}
		log.Printf("snapshot saved: %s", path)
		a.toast.Store(&toastMsg{text: "Saved " + filepath.Base(path), until: time.Now().Add(3 * time.Second)})
	}()
}

// Run drives the Gio event loop. Returns when the window is closed.
func (a *App) Run(w *app.Window) error {
	a.Menu.OnExit = func() { w.Perform(system.ActionClose) }
	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			for {
				ev, ok := gtx.Event(a.Keys.Filters()...)
				if !ok {
					break
				}
				if ke, ok := ev.(key.Event); ok && a.acceptsKey(gtx, ke) {
					a.Keys.Handle(ke)
				}
			}
			a.layoutPanel(gtx)
			e.Frame(gtx.Ops)
		}
	}
}

// DefaultWindowOptions returns the window sizing options.
func DefaultWindowOptions() []app.Option {
	return []app.Option{
		app.Title("RF Meter"),
		app.Size(unit.Dp(1120), unit.Dp(720)),
		app.MinSize(unit.Dp(920), unit.Dp(620)),
	}
}
