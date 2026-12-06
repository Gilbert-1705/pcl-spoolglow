# Changelog

All notable changes to this project are documented here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added
- Hardware guide (English and German): parts, sizing the strip, power, wiring, WLED setup, a test before mounting, mounting and troubleshooting.
- First version (0.1.0, not released): follows every printer's MMU through Prusa Connect Local's event stream and paints the slot in use on an LED strip through a WLED controller; the other slots are lit white.
- Up to four printers, each with its own controller address, LED count, first LED, gap between slots and direction. Two printers can share one controller.
- Filament colour reported by the printer as the colour of the active slot (optional), RGBW and RGB strips, periodic refresh for controllers that restarted.
