// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"testing"
	"time"

	"rfmeter/internal/meter"
)

// The level that can damage the meter is what reaches its connector:
// the reading minus the band's offset (the attenuation in line).
func TestInputLevelRemovesOffset(t *testing.T) {
	r := Reading{DBm: 22, OffsetDB: 40, OffsetKnown: true}
	if got := inputLevel(r); got != -18 {
		t.Fatalf("inputLevel = %v, want -18", got)
	}
	r.OffsetKnown = false
	if got := inputLevel(r); got != 22 {
		t.Fatalf("with unknown offset inputLevel = %v, want the raw reading 22", got)
	}
}

// Below 1 µW the meter's own linear figure is too coarse (it reports
// zero under about −50 dBm), so the display derives it from dBm.
func TestLinearPowerFallsBackToDBm(t *testing.T) {
	got := linearPower(Reading{DBm: -60, WattsW: 0})
	if got < 0.99e-9 || got > 1.01e-9 {
		t.Fatalf("linearPower at -60 dBm with a zero report = %g W, want 1 nW", got)
	}
	if got := linearPower(Reading{DBm: 22, WattsW: 0.15849}); got != 0.15849 {
		t.Fatalf("a usable report must be shown as sent, got %g", got)
	}
}

func TestClassifyLevel(t *testing.T) {
	for _, tc := range []struct {
		in   float64
		want levelState
	}{
		{-60, levelOK},
		{-10.1, levelOK},
		{-10, levelHigh},
		{-0.1, levelHigh},
		{0, levelOverload},
		{12, levelOverload},
	} {
		if got := classifyLevel(tc.in); got != tc.want {
			t.Errorf("classifyLevel(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestNiceRange(t *testing.T) {
	for _, tc := range []struct {
		lo, hi             float64
		wLo, wHi, wantStep float64
	}{
		{17.9, 23.7, 16, 24, 2},
		{-48.3, -36.1, -50, -35, 5},
		{-80, 0, -80, 0, 20},
		{-42.02, -41.98, -43, -41, 0.5}, // flat signal still gets a readable span
	} {
		lo, hi, step := niceRange(tc.lo, tc.hi)
		if lo != tc.wLo || hi != tc.wHi || step != tc.wantStep {
			t.Errorf("niceRange(%v, %v) = %v..%v step %v, want %v..%v step %v",
				tc.lo, tc.hi, lo, hi, step, tc.wLo, tc.wHi, tc.wantStep)
		}
	}
}

func TestBinLevels(t *testing.T) {
	frames := []meter.Frame{{DBm: -50}, {DBm: -49.9}, {DBm: -41}, {DBm: -40}, {DBm: -70}}
	bins := binLevels(frames, -50, -40, 10)
	if bins[0] != 2 || bins[9] != 1 {
		t.Fatalf("bins = %v, want 2 in the lowest bin and 1 in the highest", bins)
	}
	total := 0
	for _, c := range bins {
		total += c
	}
	if total != 3 {
		t.Fatalf("counted %d samples, want 3 (values outside [lo, hi) are left out)", total)
	}
}

// Hold must freeze what the trace shows even though readings keep
// arriving, and release back to live data.
func TestHoldFreezesFrames(t *testing.T) {
	a := New()
	live := []meter.Frame{{T: time.Now(), DBm: -40}}
	a.FrameSource = func() []meter.Frame { return live }

	a.toggleHold()
	live = append(live, meter.Frame{T: time.Now(), DBm: -30})
	if got := len(a.viewFrames()); got != 1 {
		t.Fatalf("on hold the view has %d frames, want the 1 captured", got)
	}
	a.toggleHold()
	if got := len(a.viewFrames()); got != 2 {
		t.Fatalf("after release the view has %d frames, want the 2 live", got)
	}
}

// The entry boxes follow the selected band, and Apply is only offered
// for a changed, valid setting.
func TestControlsPending(t *testing.T) {
	c := NewControls(newTheme())
	c.PageFreqs[2], c.PageOffsets[2] = 868, 40
	c.Selected = 'C'
	c.syncInputs()
	if c.FreqInput.Text() != "868" || c.OffsetInput.Text() != "+40.0" {
		t.Fatalf("boxes show %q / %q, want the band's 868 / +40.0", c.FreqInput.Text(), c.OffsetInput.Text())
	}
	if _, _, ok, dirty := c.pending(); !ok || dirty {
		t.Fatalf("untouched boxes: ok=%v dirty=%v, want ok and not dirty", ok, dirty)
	}
	c.OffsetInput.SetText("30")
	if _, off, ok, dirty := c.pending(); !ok || !dirty || off != 30 {
		t.Fatalf("edited offset: off=%v ok=%v dirty=%v, want 30, ok, dirty", off, ok, dirty)
	}
	c.FreqInput.SetText("")
	if _, _, ok, _ := c.pending(); ok {
		t.Fatal("an empty frequency must not be offered for Apply")
	}
}
