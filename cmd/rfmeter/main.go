// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"flag"
	"log"
	"os"
	"time"

	"gioui.org/app"

	"rfmeter/internal/meter"
	"rfmeter/internal/ui"
)

func main() {
	demo := flag.Bool("demo", false, "run from a synthetic signal, with no meter attached")
	flag.Parse()
	go func() {
		a := ui.New()
		if *demo {
			a.StartDemo()
		} else {
			c := ui.NewController(a)
			a.FrameSource = func() []meter.Frame { return c.FramesSince(60 * time.Second) }
		}
		w := new(app.Window)
		w.Option(ui.DefaultWindowOptions()...)
		// Drive redraws at ~20 Hz so the live plot scrolls smoothly.
		go func() {
			t := time.NewTicker(50 * time.Millisecond)
			for range t.C {
				w.Invalidate()
			}
		}()
		if err := a.Run(w); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}
