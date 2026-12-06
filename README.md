# MMU Spool Lights for Prusa Connect Local

*Deutsche Fassung: [README.de.md](README.de.md)*

An extension for [Prusa Connect Local](https://github.com/prusa3d/prusa-connect), the self-hosted Prusa Connect server. It lights up the spool your MMU3 is printing from: an LED strip in front of the spools shows the slot in use in colour and the other slots in white. The strip is driven by a [WLED](https://kno.wled.ge/) controller (for example an ESP32). The repository is `pcl-spoolglow`.

Status: **early development (0.1.0, not released)**. Built against Prusa Connect Local **v0.1.0-beta.3**. Not yet tested on a printer.

## How it works

1. The extension follows every printer through Prusa Connect Local's event stream. The printer reports which MMU slot is loaded; Prusa Connect Local keeps it in the printer's tool tree.
2. When the slot changes, the extension sends the new colours to the WLED controller assigned to that printer: the slot in use in `active_color` (or the filament colour the printer reports), the other slots in white at `idle_white`, the LEDs between slots off.
3. Every `refresh` all strips are painted again, so a controller that restarted shows the spools again.

The extension only reads printer state. It never operates a printer.

## Requirements

- Prusa Connect Local v0.1.0-beta.3 or newer.
- A printer with an MMU3 that reports its active slot (tested target: Prusa CORE One with MMU3).
- A WLED controller in the same network as the server, reachable over plain HTTP on port 80.
- An addressable LED strip (SK6812 RGBW recommended, WS281x/SK6812 RGB works with `white: mixed`).

## Setting up WLED

The [hardware guide](docs/hardware.md) walks through all of this step by step. In short:


1. Flash WLED onto the ESP32 (for example with the web installer at install.wled.me) and connect it to your network.
2. **LED Preferences:** LED type and colour order of your strip, the number of LEDs, the data pin, and a current limit that fits your power supply.
3. For RGBW strips set **White management → Auto-calculate white channel to "None"**. In any other mode WLED computes the white channel itself and overwrites the white the extension sends.
4. Keep **one segment (segment 0) that covers the whole strip**. The extension paints LED ranges inside segment 0.
5. Protect the controller: give it a fixed address in your router, set a settings PIN and the OTA lock (Config → Security & Updates) and change the WLED access point password (Config → WiFi Setup). WLED's API has no login; anyone in your network can change the colours.

Parts, sizing, power, wiring, a test before mounting and troubleshooting: see the **[hardware guide](docs/hardware.md)**.

## Installation

The extension is not released yet. To try it, build a release folder and install it on the server:

```bash
make core       # fetches the Prusa Connect Local source tree (Go SDK) into .core
make test
make release    # builds release/spoolglow/ and release/spoolglow-<version>.tar.gz
prusa-connect module add github.com/gilbert-1705/pcl-spoolglow@0.1.0 -from release/spoolglow -approve
```

## Settings

Up to four printers. An entry with an empty `printer_<n>` is unused.

| Option | Default | Meaning |
|---|---|---|
| `printer_<n>` | empty | Name or ID of the printer, as Prusa Connect shows it. |
| `printer_<n>_wled` | empty | Address of its WLED controller, for example `http://wled-spools.local`. Only `http://` on port 80. |
| `printer_<n>_leds` | 0 | LEDs of the strip that belong to this printer, gaps included. |
| `printer_<n>_first` | 0 | Index of the printer's first LED on the controller. Needed when one controller drives the strips of two printers. |
| `printer_<n>_gap` | 0 | LEDs between two spools that stay dark, for example behind a buffer. |
| `printer_<n>_reverse` | false | Slot 1 is at the far end of the strip, away from the controller. |
| `brightness` | 128 | Brightness of the strips, 1–255. |
| `idle_white` | 40 | White level of the spools not in use, 0 (off) to 255. |
| `white` | `channel` | `channel`: the strip's own white LEDs (RGBW). `mixed`: white from red, green and blue (RGB). |
| `active_color` | `#FF6A00` | Colour of the spool in use. |
| `filament_color` | true | Use the filament colour the printer reports for the slot in use, when it reports one. |
| `refresh` | 30s | How often every strip is painted again (5 s to 10 min). |

The five slots share the LEDs that are left after the gaps as evenly as possible. Example: 59 LEDs without gaps give slots of 12, 12, 12, 12 and 11 LEDs.

## Network and security

- The only connections the extension makes outside Prusa Connect are HTTP requests to the WLED controllers in `printer_<n>_wled` (declared under `egress` in `module.yaml`). It sends LED positions, colours and brightness, no print data.
- Addresses with another scheme, port, a user, a path or a query are refused. Redirects are not followed, proxy settings are ignored, every request times out after 3 seconds.
- Details for reviewers: [docs/security-notes.md](docs/security-notes.md). Reporting vulnerabilities: [SECURITY.md](SECURITY.md).

## Limitations and plans

- The next spool does not blink before a change yet. The printer does not report the next slot; it has to be read from the G-code.
- Settings are plain options for now; a settings page with presets and a test button is planned.
- At most four printers, because every controller address is declared as its own egress entry.

## Licence

MIT, see [LICENSE](LICENSE).
