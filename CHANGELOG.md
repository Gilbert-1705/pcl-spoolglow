# Changelog

All notable changes to this project are documented here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added
- 0.2.0 (not released): a "Spool lights" card on each printer's Printer tab that assigns the printer to a controller and cuts its strip into slots, with presets, a preview of the cut and a test button per slot, and an overview with the setup steps on the extension's settings page. Both show and change only printers the person may observe.
- Up to eight controllers (`controller_1` … `controller_8`); any number of printers, several on one controller. The strips are kept in `printers.json` in the module's data directory.
- During a filament change the slot that was loaded pulses. A hook is ready for the target slot once the printer reports it.
- After a finished print the whole strip shows `finished_color` until the printer leaves that state (`off` turns it off).
- `idle_color` (white or a colour) and `idle_brightness`; with `follow_chamber` the idle slots dim with the CORE One's chamber light.

### Changed
- The per-printer options `printer_<n>`, `printer_<n>_wled`, `_leds`, `_first`, `_gap` and `_reverse` are replaced by the controller options and the card on each printer. `idle_white` is now `idle_brightness`.

### Added in 0.1.0
- Hardware guide (English and German): parts, sizing the strip, power, wiring, WLED setup, a test before mounting, mounting and troubleshooting.
- First version (0.1.0, not released): follows every printer's MMU through Prusa Connect Local's event stream and paints the slot in use on an LED strip through a WLED controller; the other slots are lit white.
- Up to four printers (0.1.0), each with its own controller address, LED count, first LED, gap between slots and direction. Two printers can share one controller.
- Filament colour reported by the printer as the colour of the active slot (optional), RGBW and RGB strips, periodic refresh for controllers that restarted.
