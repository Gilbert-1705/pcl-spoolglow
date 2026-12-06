package config

import (
	"errors"
	"testing"
	"time"

	"github.com/gilbert-1705/pcl-spoolglow/internal/wled"
)

// defaults are the values module.yaml gives every option.
func defaults() Settings {
	return Settings{
		Brightness: 128, IdleWhite: 40, White: WhiteChannel,
		ActiveColor: "#FF6A00", FilamentColor: true, Refresh: "30s",
	}
}

func TestNoPrinterIsValid(t *testing.T) {
	got, err := defaults().Check()
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Bindings) != 0 {
		t.Fatalf("bindings %v, want none", got.Bindings)
	}

	want := Look{
		Brightness: 128, Idle: wled.Color{0, 0, 0, 40}, Gap: wled.Off,
		Active: wled.Color{255, 106, 0, 0}, FilamentColor: true, Refresh: 30 * time.Second,
	}
	if got.Look != want {
		t.Fatalf("look %+v, want %+v", got.Look, want)
	}
}

func TestTwoPrintersOnOneController(t *testing.T) {
	s := defaults()
	s.Printer1, s.Printer1WLED, s.Printer1LEDs = "Printer A", "http://wled.example", 59
	s.Printer3, s.Printer3WLED, s.Printer3LEDs, s.Printer3First, s.Printer3Gap = "Printer B", "http://wled.example", 75, 59, 3

	got, err := s.Check()
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Bindings) != 2 || got.Bindings[0].Printer != "Printer A" || got.Bindings[1].Printer != "Printer B" {
		t.Fatalf("bindings %+v", got.Bindings)
	}

	if got.Bindings[1].Plan.Slots[0].Start != 59 {
		t.Fatalf("printer B starts at LED %d, want 59", got.Bindings[1].Plan.Slots[0].Start)
	}
}

func TestMixedWhite(t *testing.T) {
	s := defaults()
	s.White = WhiteMixed

	got, err := s.Check()
	if err != nil {
		t.Fatal(err)
	}

	if got.Look.Idle != (wled.Color{40, 40, 40, 0}) {
		t.Fatalf("idle %v, want mixed white", got.Look.Idle)
	}
}

func TestCheckRefuses(t *testing.T) {
	cases := map[string]func(*Settings){
		"brightness 0":       func(s *Settings) { s.Brightness = 0 },
		"brightness 256":     func(s *Settings) { s.Brightness = 256 },
		"idle white 300":     func(s *Settings) { s.IdleWhite = 300 },
		"unknown white":      func(s *Settings) { s.White = "warm" },
		"bad colour":         func(s *Settings) { s.ActiveColor = "orange" },
		"refresh too short":  func(s *Settings) { s.Refresh = "1s" },
		"refresh not a time": func(s *Settings) { s.Refresh = "often" },
		"printer without address": func(s *Settings) {
			s.Printer1, s.Printer1LEDs = "A", 59
		},
		"printer without LEDs": func(s *Settings) {
			s.Printer1, s.Printer1WLED = "A", "http://wled.example"
		},
		"https address": func(s *Settings) {
			s.Printer1, s.Printer1WLED, s.Printer1LEDs = "A", "https://wled.example", 59
		},
		"same printer twice": func(s *Settings) {
			s.Printer1, s.Printer1WLED, s.Printer1LEDs = "A", "http://one.example", 59
			s.Printer2, s.Printer2WLED, s.Printer2LEDs = " a ", "http://two.example", 59
		},
		"overlapping LEDs": func(s *Settings) {
			s.Printer1, s.Printer1WLED, s.Printer1LEDs = "A", "http://wled.example", 59
			s.Printer2, s.Printer2WLED, s.Printer2LEDs, s.Printer2First = "B", "http://wled.example:80/", 75, 58
		},
	}

	for name, change := range cases {
		s := defaults()
		change(&s)

		if _, err := s.Check(); !errors.Is(err, ErrSettings) {
			t.Errorf("%s: err %v, want ErrSettings", name, err)
		}
	}
}

func TestUnusedEntryIsIgnored(t *testing.T) {
	s := defaults()
	s.Printer2WLED, s.Printer2LEDs = "not even an address", -5

	if _, err := s.Check(); err != nil {
		t.Fatalf("an entry without a printer name was checked: %v", err)
	}
}

func TestParseColor(t *testing.T) {
	for in, want := range map[string]wled.Color{
		"#000000":   {},
		"#FF6A00":   {255, 106, 0, 0},
		"#ff6a00":   {255, 106, 0, 0},
		"#11223380": {0x11, 0x22, 0x33, 0},
	} {
		got, err := ParseColor(in)
		if err != nil || got != want {
			t.Errorf("ParseColor(%q) = %v, %v; want %v", in, got, err, want)
		}
	}

	for _, bad := range []string{"", "FF6A00", "#FF6A0", "#GG0000", "#FF6A00F"} {
		if _, err := ParseColor(bad); err == nil {
			t.Errorf("ParseColor(%q) gave no error", bad)
		}
	}
}
