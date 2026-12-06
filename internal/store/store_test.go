package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func only(ns ...int) Controllers {
	return func(n int) bool {
		for _, m := range ns {
			if m == n {
				return true
			}
		}

		return false
	}
}

func TestEmptyStore(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	if len(s.Printers()) != 0 {
		t.Fatalf("printers %v, want none", s.Printers())
	}
}

func TestReplaceAndReopen(t *testing.T) {
	dir := t.TempDir()

	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	want := []Printer{
		{DeviceID: "a1", Controller: 1, LEDs: 59},
		{DeviceID: "b2", Controller: 2, LEDs: 75, Gap: 3, Reverse: true},
	}
	if err = s.Replace(want, only(1, 2)); err != nil {
		t.Fatal(err)
	}

	again, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	got := again.Printers()
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("reopened %+v, want %+v", got, want)
	}

	info, err := os.Stat(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm()&0o077 != 0 {
		t.Errorf("file mode %v is readable by others", info.Mode().Perm())
	}

	leftovers, _ := filepath.Glob(filepath.Join(dir, "*.tmp"))
	if len(leftovers) != 0 {
		t.Errorf("temporary files left: %v", leftovers)
	}
}

func TestPrintersIsACopy(t *testing.T) {
	s, _ := Open(t.TempDir())
	_ = s.Replace([]Printer{{DeviceID: "a1", Controller: 1, LEDs: 59}}, only(1))

	got := s.Printers()
	got[0].LEDs = 1

	if s.Printers()[0].LEDs != 59 {
		t.Fatal("changing the answer changed the store")
	}
}

func TestCheckRefuses(t *testing.T) {
	ok := Printer{DeviceID: "a1", Controller: 1, LEDs: 59}

	cases := map[string][]Printer{
		"no id":           {{Controller: 1, LEDs: 59}},
		"path in id":      {{DeviceID: "../x", Controller: 1, LEDs: 59}},
		"unknown control": {{DeviceID: "a1", Controller: 3, LEDs: 59}},
		"controller 0":    {{DeviceID: "a1", Controller: 0, LEDs: 59}},
		"no LEDs":         {{DeviceID: "a1", Controller: 1}},
		"twice":           {ok, ok},
		"overlap": {
			ok,
			{DeviceID: "b2", Controller: 1, LEDs: 30, First: 58},
		},
	}

	for name, printers := range cases {
		if err := Check(printers, only(1, 2)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err %v, want ErrInvalid", name, err)
		}
	}

	many := make([]Printer, MaxPrinters+1)
	if err := Check(many, only(1)); !errors.Is(err, ErrInvalid) {
		t.Errorf("too many: err %v", err)
	}
}

func TestSameLEDsOnDifferentControllers(t *testing.T) {
	printers := []Printer{
		{DeviceID: "a1", Controller: 1, LEDs: 59},
		{DeviceID: "b2", Controller: 2, LEDs: 59},
	}

	if err := Check(printers, only(1, 2)); err != nil {
		t.Fatal(err)
	}
}

func TestRefusedReplaceKeepsOld(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir)
	_ = s.Replace([]Printer{{DeviceID: "a1", Controller: 1, LEDs: 59}}, only(1))

	if err := s.Replace([]Printer{{DeviceID: "a1", Controller: 5, LEDs: 59}}, only(1)); err == nil {
		t.Fatal("an unknown controller was kept")
	}

	if s.Printers()[0].Controller != 1 {
		t.Fatal("a refused write changed the store")
	}
}

func TestBrokenFileIsAnError(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Open(dir); err == nil {
		t.Fatal("a broken file was read as empty")
	}

	big := strings.Repeat(" ", maxFile+1)
	if err := os.WriteFile(filepath.Join(dir, fileName), []byte(big), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Open(dir); err == nil {
		t.Fatal("an oversized file was read")
	}
}
