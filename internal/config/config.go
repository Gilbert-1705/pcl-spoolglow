// Package config reads and checks the module's settings as module.yaml
// declares them. The host fills in every default and sends the result on
// plugin.configure.
package config

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gilbert-1705/pcl-spoolglow/internal/layout"
	"github.com/gilbert-1705/pcl-spoolglow/internal/wled"
)

// Printers is how many printers the settings can name. Each needs its own
// option for the controller address, because module.yaml declares every
// address the module connects to as one egress entry.
const Printers = 4

// Slots is the number of spools of an MMU3.
const Slots = 5

// ErrSettings is wrapped by every error about settings that cannot be used.
var ErrSettings = errors.New("the spool light settings are not usable")

// White says how a slot is lit white.
const (
	// WhiteChannel uses the strip's own white LEDs (RGBW strips).
	WhiteChannel = "channel"
	// WhiteMixed mixes white from red, green and blue (RGB strips).
	WhiteMixed = "mixed"
)

// Settings is the configuration as the host sends it. The printer_<n>
// fields are flattened here; Check turns them into Bindings.
type Settings struct {
	Printer1        string `json:"printer_1"`
	Printer1WLED    string `json:"printer_1_wled"`
	Printer1LEDs    int    `json:"printer_1_leds"`
	Printer1First   int    `json:"printer_1_first"`
	Printer1Gap     int    `json:"printer_1_gap"`
	Printer1Reverse bool   `json:"printer_1_reverse"`

	Printer2        string `json:"printer_2"`
	Printer2WLED    string `json:"printer_2_wled"`
	Printer2LEDs    int    `json:"printer_2_leds"`
	Printer2First   int    `json:"printer_2_first"`
	Printer2Gap     int    `json:"printer_2_gap"`
	Printer2Reverse bool   `json:"printer_2_reverse"`

	Printer3        string `json:"printer_3"`
	Printer3WLED    string `json:"printer_3_wled"`
	Printer3LEDs    int    `json:"printer_3_leds"`
	Printer3First   int    `json:"printer_3_first"`
	Printer3Gap     int    `json:"printer_3_gap"`
	Printer3Reverse bool   `json:"printer_3_reverse"`

	Printer4        string `json:"printer_4"`
	Printer4WLED    string `json:"printer_4_wled"`
	Printer4LEDs    int    `json:"printer_4_leds"`
	Printer4First   int    `json:"printer_4_first"`
	Printer4Gap     int    `json:"printer_4_gap"`
	Printer4Reverse bool   `json:"printer_4_reverse"`

	Brightness    int    `json:"brightness"`
	IdleWhite     int    `json:"idle_white"`
	White         string `json:"white"`
	ActiveColor   string `json:"active_color"`
	FilamentColor bool   `json:"filament_color"`
	Refresh       string `json:"refresh"`
}

// Binding ties one printer to the LEDs that show its spools.
type Binding struct {
	// Printer is the name or ID of the printer, as the operator wrote it.
	Printer string
	// Endpoint is the state API of the controller, from wled.Endpoint.
	Endpoint string
	Strip    layout.Strip
	Plan     layout.Plan
}

// Look is how every strip is painted.
type Look struct {
	Brightness    int
	Idle          wled.Color
	Gap           wled.Color
	Active        wled.Color
	FilamentColor bool
	Refresh       time.Duration
}

// Checked is the settings after Check.
type Checked struct {
	Bindings []Binding
	Look     Look
}

type raw struct {
	printer, address string
	leds, first, gap int
	reverse          bool
}

func (s Settings) raws() [Printers]raw {
	return [Printers]raw{
		{s.Printer1, s.Printer1WLED, s.Printer1LEDs, s.Printer1First, s.Printer1Gap, s.Printer1Reverse},
		{s.Printer2, s.Printer2WLED, s.Printer2LEDs, s.Printer2First, s.Printer2Gap, s.Printer2Reverse},
		{s.Printer3, s.Printer3WLED, s.Printer3LEDs, s.Printer3First, s.Printer3Gap, s.Printer3Reverse},
		{s.Printer4, s.Printer4WLED, s.Printer4LEDs, s.Printer4First, s.Printer4Gap, s.Printer4Reverse},
	}
}

// Check validates the settings. A printer entry with an empty name is
// unused; its other fields are ignored.
func (s Settings) Check() (Checked, error) {
	var out Checked

	look, err := s.look()
	if err != nil {
		return Checked{}, err
	}

	out.Look = look

	seen := map[string]int{}

	for i, r := range s.raws() {
		n := i + 1

		name := strings.TrimSpace(r.printer)
		if name == "" {
			continue
		}

		if first, dup := seen[strings.ToLower(name)]; dup {
			return Checked{}, fmt.Errorf("%w: printer_%d and printer_%d name the same printer", ErrSettings, first, n)
		}

		seen[strings.ToLower(name)] = n

		endpoint, err := wled.Endpoint(r.address)
		if err != nil {
			return Checked{}, fmt.Errorf("%w: printer_%d_wled: %w", ErrSettings, n, err)
		}

		strip := layout.Strip{LEDs: r.leds, First: r.first, Gap: r.gap, Slots: Slots, Reverse: r.reverse}

		plan, err := strip.Cut()
		if err != nil {
			return Checked{}, fmt.Errorf("%w: printer_%d: %w", ErrSettings, n, err)
		}

		out.Bindings = append(out.Bindings, Binding{Printer: name, Endpoint: endpoint, Strip: strip, Plan: plan})
	}

	for i, a := range out.Bindings {
		for _, b := range out.Bindings[i+1:] {
			if a.Endpoint == b.Endpoint && layout.Overlaps(a.Strip, b.Strip) {
				return Checked{}, fmt.Errorf("%w: %q and %q share LEDs on the same controller", ErrSettings, a.Printer, b.Printer)
			}
		}
	}

	return out, nil
}

func (s Settings) look() (Look, error) {
	if s.Brightness < 1 || s.Brightness > 255 {
		return Look{}, fmt.Errorf("%w: brightness is %d and has to be 1 to 255", ErrSettings, s.Brightness)
	}

	if s.IdleWhite < 0 || s.IdleWhite > 255 {
		return Look{}, fmt.Errorf("%w: idle_white is %d and has to be 0 to 255", ErrSettings, s.IdleWhite)
	}

	active, err := ParseColor(s.ActiveColor)
	if err != nil {
		return Look{}, fmt.Errorf("%w: active_color: %w", ErrSettings, err)
	}

	w := uint8(s.IdleWhite)

	var idle wled.Color

	switch strings.ToLower(strings.TrimSpace(s.White)) {
	case "", WhiteChannel:
		idle = wled.Color{0, 0, 0, w}
	case WhiteMixed:
		idle = wled.Color{w, w, w, 0}
	default:
		return Look{}, fmt.Errorf("%w: white is %q and has to be %s or %s", ErrSettings, s.White, WhiteChannel, WhiteMixed)
	}

	refresh, err := time.ParseDuration(strings.TrimSpace(s.Refresh))
	if err != nil || refresh < 5*time.Second || refresh > 10*time.Minute {
		return Look{}, fmt.Errorf("%w: refresh is %q and has to be a duration from 5s to 10m", ErrSettings, s.Refresh)
	}

	return Look{
		Brightness: s.Brightness, Idle: idle, Gap: wled.Off, Active: active,
		FilamentColor: s.FilamentColor, Refresh: refresh,
	}, nil
}

// ParseColor reads #rrggbb, or #rrggbbaa as a printer reports a filament
// colour (the alpha is dropped). The white channel stays off.
func ParseColor(text string) (wled.Color, error) {
	t := strings.TrimSpace(text)
	if !strings.HasPrefix(t, "#") || (len(t) != 7 && len(t) != 9) {
		return wled.Color{}, errors.New("a colour is written #rrggbb")
	}

	var c wled.Color

	for i := range 3 {
		v, err := strconv.ParseUint(t[1+2*i:3+2*i], 16, 8)
		if err != nil {
			return wled.Color{}, errors.New("a colour is written #rrggbb")
		}

		c[i] = uint8(v)
	}

	return c, nil
}
