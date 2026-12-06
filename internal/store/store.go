// Package store keeps which printer uses which LED controller and how its
// strip is cut into slots. It is edited on the module's settings page and
// kept as one JSON file in the module's data directory.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"

	"github.com/gilbert-1705/pcl-spoolglow/internal/layout"
)

// Slots is the number of spools of an MMU3.
const Slots = 5

// MaxPrinters bounds how many printers the store holds. It is a guard
// against a runaway request, not a product limit.
const MaxPrinters = 64

// maxFile bounds how much of the file is read.
const maxFile = 1 << 20

// fileName is the file in the data directory.
const fileName = "printers.json"

// ErrInvalid is wrapped by every error about an assignment that cannot be
// kept.
var ErrInvalid = errors.New("the printer settings are not usable")

// deviceID is what a printer ID may look like: the host gives UUIDs and
// short IDs, nothing with path or control characters.
var deviceID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

// Printer is one printer's strip.
type Printer struct {
	// DeviceID is the printer's ID in Prusa Connect.
	DeviceID string `json:"device_id"`
	// Controller is the number of the controller option, 1 to 8.
	Controller int `json:"controller"`
	// LEDs, First, Gap and Reverse describe the strip, see layout.Strip.
	LEDs    int  `json:"leds"`
	First   int  `json:"first"`
	Gap     int  `json:"gap"`
	Reverse bool `json:"reverse"`
}

// Strip is the printer's strip as the layout package describes it.
func (p Printer) Strip() layout.Strip {
	return layout.Strip{LEDs: p.LEDs, First: p.First, Gap: p.Gap, Slots: Slots, Reverse: p.Reverse}
}

// Controllers says which controller numbers are set.
type Controllers func(n int) bool

// Check validates a set of printers: known controller, a strip that can be
// cut, each printer once, and no two strips sharing an LED on one
// controller.
//
// A strip already in before, unchanged, may name a controller that is no
// longer set up: it stays dark but does not keep anyone from saving. A
// changed or new strip must name a controller that is set up.
func Check(printers []Printer, configured Controllers, before []Printer) error {
	if len(printers) > MaxPrinters {
		return fmt.Errorf("%w: %d printers, at most %d", ErrInvalid, len(printers), MaxPrinters)
	}

	seen := map[string]bool{}

	for i, p := range printers {
		if !deviceID.MatchString(p.DeviceID) {
			return fmt.Errorf("%w: entry %d names no valid printer", ErrInvalid, i+1)
		}

		if seen[p.DeviceID] {
			return fmt.Errorf("%w: a printer is listed twice", ErrInvalid)
		}

		seen[p.DeviceID] = true

		if !set(configured, p.Controller) && !slices.Contains(before, p) {
			return fmt.Errorf("%w: controller %d is not set up in the extension's settings", ErrInvalid, p.Controller)
		}

		if err := p.Strip().Check(); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalid, err)
		}
	}

	for i, a := range printers {
		for _, b := range printers[i+1:] {
			if a.Controller == b.Controller && set(configured, a.Controller) && layout.Overlaps(a.Strip(), b.Strip()) {
				return fmt.Errorf("%w: two printers share LEDs on controller %d", ErrInvalid, a.Controller)
			}
		}
	}

	return nil
}

// Store is the file of printers in a data directory.
type Store struct {
	path string

	mu       sync.Mutex
	printers []Printer
}

// Open reads the file in dir, or starts empty when there is none. A file
// that cannot be read as printers is an error: it is left as it is.
func Open(dir string) (*Store, error) {
	s := &Store{path: filepath.Join(dir, fileName)}

	raw, err := readLimited(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read the printer settings: %w", err)
	}

	var file struct {
		Printers []Printer `json:"printers"`
	}
	if err = json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("read the printer settings: %w", err)
	}

	s.printers = file.Printers

	return s, nil
}

func readLimited(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	raw, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		return nil, err
	}

	if len(raw) > maxFile {
		return nil, errors.New("the file is too large")
	}

	return raw, nil
}

// Printers answers a copy of the printers.
func (s *Store) Printers() []Printer {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.printers)
}

// Replace checks printers and writes them, atomically: a crash leaves the
// old file or the new one, never half of it.
func (s *Store) Replace(printers []Printer, configured Controllers) error {
	if err := Check(printers, configured, s.Printers()); err != nil {
		return err
	}

	raw, err := json.MarshalIndent(struct {
		Printers []Printer `json:"printers"`
	}{Printers: printers}, "", "  ")
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	tmp, err := os.CreateTemp(filepath.Dir(s.path), fileName+".*.tmp")
	if err != nil {
		return fmt.Errorf("write the printer settings: %w", err)
	}

	_, err = tmp.Write(append(raw, '\n'))
	if syncErr := tmp.Sync(); err == nil {
		err = syncErr
	}

	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}

	if err == nil {
		err = os.Rename(tmp.Name(), s.path)
	}

	if err != nil {
		_ = os.Remove(tmp.Name())

		return fmt.Errorf("write the printer settings: %w", err)
	}

	s.printers = slices.Clone(printers)

	return nil
}

// set reports whether controller n is set up.
func set(configured Controllers, n int) bool {
	return configured != nil && configured(n)
}
