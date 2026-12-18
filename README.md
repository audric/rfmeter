# rfmeter

A native desktop front panel (Linux and Windows) for the Chinese USB RF Power Meter V3
(USB VID `0483` / PID `5740`, enumerates as a STM32 CDC ACM virtual
serial port at 921600 baud).

![device](docs/device.jpg)

The meter streams a single scalar power reading. This app presents it
like a bench instrument: a large numeric readout with min / max /
average over the last 60 s, a bar showing how close the input is to the
meter's damage threshold, a rolling trace with the distribution of the
same samples alongside, and the meter's 8 calibration "bands" with
per-band frequency and offset.

![interface](docs/interface.png)

## Build & run

```bash
go build -ldflags="-s -w" -o rfmeter ./cmd/rfmeter
./rfmeter
```

Or via the Makefile: `make` (Linux binary), `make windows` (cross-build
`rfmeter.exe`), `make all`, `make run`, `make test`, `make clean`. On
Windows without `make`, use `.\build.ps1` (same targets) — see
[Building on Windows](docs/windows-build.md).

Requires:
- Go 1.22+ (1.25+ pulled in transitively by `go.bug.st/serial`)
- System libs (Debian/Ubuntu): `libxkbcommon-x11-dev libx11-xcb-dev`
  (plus the normal X11 / Wayland / EGL devel packages Gio needs)
- User in the `dialout` group to read `/dev/ttyACM*`

On Windows the system libs and `dialout` group don't apply — see
[Building on Windows](docs/windows-build.md).

To look around without a meter attached, run `./rfmeter -demo`: the
panel is driven by a synthetic signal and nothing is sent to any port.

## Tests

```bash
go test ./...
```

Parser, ring buffer, stats, and CSV logger have unit coverage, as do
the panel's calculations (input level, axis scaling, distribution
binning, hold, band-settings validation). The drawing itself is
verified manually against the live meter.

## How it works

- **Auto-detect**: on startup the app enumerates USB serial ports and
  connects to the first one matching the meter's VID/PID. The status
  bar shows the connection state and port; if you unplug, it turns red
  and a 1 s ticker reconnects on replug.
- **Input level**: the reading includes the selected band's offset (the
  attenuation you have in line), so the bar under the readout shows
  what actually reaches the connector — reading minus offset — against
  the 0 dBm limit, with the highest level of the last 60 s held as a
  tick. The status bar flags `HIGH LEVEL` within 10 dB of the limit and
  `OVERLOAD` at or above it.
- **Bands (F3–F10)**: the meter has 8 calibration entries, each with
  a frequency (MHz) and offset (dB). Pre-populated with the factory
  defaults (100, 200, 300, 400, 1000, 2000, 5000, 6000 MHz) on first
  launch; refreshed from the meter on connect. Clicking a band (or
  pressing its F-key) re-sends the stored config to the meter, which
  switches its active calibration to that band.
- **Band settings**: the frequency and offset boxes show the selected
  band's stored values. Change one and click Apply to write it to the
  meter.
- **Sample rate**: slow / medium / fast — sent to the meter as the
  serial commands `S0` / `S1` / `S2`.
- **Hold (Space)**: freezes the trace, distribution and statistics.
  The readout and the input level bar stay live.
- **Record CSV (F11)**: writes `rfmeter_YYYYMMDD_HHMMSS.csv` to CWD
  with `time_iso,dbm,linear_w,unit,page` columns. Toggle to stop.
- **Save image (F12)**: saves a 1920×1080 PNG of the measurement
  (readout, statistics, trace and distribution).
- **Attenuator calculator (F2)**: given expected source power and the
  meter's max safe input (default 0 dBm), computes the attenuation
  you need to add, and can write it as the selected band's offset.

Every keyboard action also has a labelled key in the bar at the bottom
of the window.

> [!CAUTION]
> **Use attenuators. Use attenuators. Use attenuators.** The meter's
> safe input ceiling is **0 dBm (1 mW)**. Most real transmitters —
> handhelds, LoRa nodes, anything with a PA — put out **+20 to +30 dBm
> (0.1–1 W)** and will destroy the meter the instant you connect them.
> Always insert an attenuator (rated for the full source power) inline
> first. See [Testing Meshtastic devices](docs/meshtastic-testing.md)
> for sizing examples.

## Guides

- [Testing Meshtastic devices](docs/meshtastic-testing.md) — measuring
  LoRa node TX power safely: W↔dBm table and attenuator examples.
- [Building on Windows](docs/windows-build.md) — cross-platform build,
  COM-port notes, and cross-compiling.

## Keyboard

| Key | Action |
|---|---|
| F1 | Help and shortcuts |
| F2 | Attenuator calculator |
| F3..F10 | Select band |
| F11 | Start / stop recording to CSV |
| F12 | Save the measurement as a PNG image |
| Space | Hold / resume the trace and statistics |
| Esc | Close a dialog or the menu |

While a dialog is open only Esc acts. Each action is also a labelled
key in the bar at the bottom of the window.

## Project layout

```
cmd/rfmeter/      main, wires Controller + Gio window
internal/meter/   serial I/O, frame parser, config parser
internal/state/   ring buffer of frames, rolling stats, CSV log
internal/ui/      Gio front panel, widgets, dialogs, image rendering
docs/             spec, plan, device photo, vendor docs
```

## Protocol notes

- Streaming frame is 12 ASCII bytes: `a±DDDLLLLL[uwm]A`
  - `±DDD` = dBm × 10 (e.g. `-392` = -39.2 dBm)
  - `LLLLL` = linear power × 100
  - unit byte: `u` µW, `m` mW, `w` W
  - example: `a-39200011uA` = -39.2 dBm = 0.11 µW
- Commands end with `\r\n`:
  - `S0`/`S1`/`S2` — sample rate
  - `<A-H><freq><±off.o>` — set/activate band (e.g. `A2400+10.0`)
  - `Read` — dump current 8-band config as `R<freq><±off.o>` × 8
- The firmware echoes recent host writes back into the stream; the
  parser is garbage-tolerant.

Vendor's original docs are in `docs/rfmeter_doc.txt` (plain text
extract) and `rf_power_meter_100khz_to10Ghz/Dock/USB-RF-Power-Meter.docx`
(extracted from the vendor zip).

## License

Copyright (C) 2026 Audric IW1GEU

This program is free software: you can redistribute it and/or modify it
under the terms of the GNU General Public License as published by the
Free Software Foundation, either version 3 of the License, or (at your
option) any later version. It is distributed WITHOUT ANY
WARRANTY; see [LICENSE](LICENSE) for the full text.

### Third-party licenses

Binaries include the following libraries:

- [Gio](https://gioui.org) — MIT / Unlicense
- [JetBrains Mono](https://github.com/JetBrains/JetBrainsMono) typeface
  — SIL Open Font License 1.1 (see
  [internal/ui/fonts/OFL.txt](internal/ui/fonts/OFL.txt))
- [fogleman/gg](https://github.com/fogleman/gg) — MIT
- [golang/freetype](https://github.com/golang/freetype) — FreeType
  License. Portions of this software are copyright © The FreeType
  Project (www.freetype.org). All rights reserved.
- [go.bug.st/serial](https://github.com/bugst/go-serial) — BSD-3-Clause
- `golang.org/x/*` — BSD-3-Clause
