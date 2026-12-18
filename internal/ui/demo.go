// SPDX-License-Identifier: GPL-3.0-or-later

package ui

import (
	"math"
	"math/rand"
	"time"

	"rfmeter/internal/meter"
	"rfmeter/internal/state"
)

// StartDemo drives the panel from a synthetic signal instead of a meter,
// so the interface can be explored (and screenshots taken) with no
// hardware attached. Nothing is sent to any serial port.
func (a *App) StartDemo() {
	c := a.Controls
	c.PageFreqs = [8]int{144, 433, 868, 915, 1296, 2400, 5000, 6000}
	c.PageOffsets = [8]float64{0, 0, 40, 40, 0, 0, 0, 0}
	c.Selected = 'C'
	c.Rate = RateS2
	c.Connected = true
	c.PortLabel = "demo signal — no meter attached"
	c.OnPageSelect = func(byte) {}
	c.OnRateSelect = func(Rate) {}
	c.OnApply = func(letter byte, freq int, off float64) {
		i := int(letter - 'A')
		c.PageFreqs[i], c.PageOffsets[i] = freq, off
	}
	a.Attenuator.OnApply = func(rec float64) {
		c.PageOffsets[c.selIndex()] = math.Round(rec*10) / 10
		a.ShowAttenuator = false
	}
	a.Keys.OnSelectPage = func(l byte) { c.Selected = l }
	a.Keys.OnToggleLog = func() {
		a.toast.Store(&toastMsg{text: "Recording is unavailable in demo mode", until: time.Now().Add(3 * time.Second)})
	}

	buf := state.NewBuffer(12000)
	rng := rand.New(rand.NewSource(1))
	// A carrier that sits near −18 dBm at the connector, with slow drift,
	// noise, and an occasional short fade.
	sample := func(t time.Time) meter.Frame {
		s := float64(t.UnixNano()) / 1e9
		atInput := -18.2 + 0.5*math.Sin(s/7) + 0.12*rng.NormFloat64()
		if math.Mod(s, 23) < 1.6 {
			atInput -= 2.4
		}
		dbm := math.Round((atInput+c.PageOffsets[c.selIndex()])*10) / 10
		return meter.Frame{T: t, DBm: dbm, LinearW: math.Pow(10, dbm/10) / 1000}
	}
	const period = 20 * time.Millisecond
	now := time.Now()
	for t := now.Add(-time.Duration(a.Plot.WindowSec) * time.Second); t.Before(now); t = t.Add(period) {
		buf.Append(sample(t))
	}
	a.fakeFrames = nil
	a.FrameSource = func() []meter.Frame {
		return buf.Since(time.Now().Add(-time.Duration(a.Plot.WindowSec) * time.Second))
	}
	go func() {
		for t := range time.Tick(period) {
			f := sample(t)
			buf.Append(f)
			i := c.selIndex()
			a.Read = Reading{
				DBm: f.DBm, WattsW: f.LinearW, Valid: true,
				Page: c.Selected, FreqMHz: c.PageFreqs[i],
				OffsetDB: c.PageOffsets[i], OffsetKnown: true, Rate: c.Rate,
			}
		}
	}()
}
