// Package layout turns the description of one LED strip in front of an MMU's
// spools into LED ranges: one range per slot, and the gaps between them.
//
// The strip is described by how many LEDs belong to the printer, where they
// start on the controller, how many LEDs sit between two slots (for example
// behind a buffer) and whether slot 1 is at the far end of the strip. The
// slots share what is left after the gaps as evenly as possible; the first
// slots get one LED more when it does not divide.
package layout

import (
	"errors"
	"fmt"
)

// Limits of a layout. A WLED controller drives at most a few thousand LEDs;
// these bounds keep every range small enough to send in one request.
const (
	// MaxLEDs is the most LEDs one printer may use.
	MaxLEDs = 1000
	// MaxFirst is the highest index the first LED of a printer may have.
	MaxFirst = 4000
	// MaxGap is the widest gap between two slots. It keeps the sum of the
	// gaps far from overflowing; a gap wider than a whole strip makes no sense.
	MaxGap = MaxLEDs
	// MinSlots and MaxSlots bound the number of spools. An MMU3 has five.
	MinSlots = 1
	MaxSlots = 16
)

// ErrLayout is wrapped by every error about a layout that cannot be used.
var ErrLayout = errors.New("the LED layout is not usable")

// Strip describes the LEDs of one printer.
type Strip struct {
	// LEDs is how many LEDs belong to this printer.
	LEDs int
	// First is the index of the printer's first LED on the controller, 0
	// when the strip belongs to this printer alone.
	First int
	// Gap is how many LEDs sit between two neighbouring slots.
	Gap int
	// Slots is the number of spools.
	Slots int
	// Reverse puts slot 1 at the far end of the strip, away from the
	// controller.
	Reverse bool
}

// Range is a half-open range of LED indices on the controller, [Start, Stop).
type Range struct {
	Start, Stop int
}

// Len is the number of LEDs in the range.
func (r Range) Len() int { return r.Stop - r.Start }

// Plan is a strip cut into slots and gaps.
type Plan struct {
	// Slots holds one range per slot, slot 1 first.
	Slots []Range
	// Gaps holds the ranges between slots, from the controller outwards.
	Gaps []Range
}

// Check reports whether the strip can be cut into its slots.
func (s Strip) Check() error {
	switch {
	case s.Slots < MinSlots || s.Slots > MaxSlots:
		return fmt.Errorf("%w: %d slots, allowed are %d to %d", ErrLayout, s.Slots, MinSlots, MaxSlots)
	case s.LEDs < 1 || s.LEDs > MaxLEDs:
		return fmt.Errorf("%w: %d LEDs, allowed are 1 to %d", ErrLayout, s.LEDs, MaxLEDs)
	case s.First < 0 || s.First > MaxFirst:
		return fmt.Errorf("%w: first LED %d, allowed is 0 to %d", ErrLayout, s.First, MaxFirst)
	case s.Gap < 0 || s.Gap > MaxGap:
		return fmt.Errorf("%w: a gap of %d LEDs, allowed is 0 to %d", ErrLayout, s.Gap, MaxGap)
	}

	if lit := s.LEDs - s.Gap*(s.Slots-1); lit < s.Slots {
		return fmt.Errorf("%w: %d LEDs with gaps of %d leave less than one LED for each of %d slots",
			ErrLayout, s.LEDs, s.Gap, s.Slots)
	}

	return nil
}

// Cut cuts the strip into its slots and gaps.
func (s Strip) Cut() (Plan, error) {
	if err := s.Check(); err != nil {
		return Plan{}, err
	}

	lit := s.LEDs - s.Gap*(s.Slots-1)
	each, extra := lit/s.Slots, lit%s.Slots

	// Positions from the controller outwards.
	ranges := make([]Range, s.Slots)
	gaps := make([]Range, 0, s.Slots-1)

	at := s.First
	for i := range s.Slots {
		width := each
		if i < extra {
			width++
		}

		ranges[i] = Range{Start: at, Stop: at + width}
		at += width

		if i < s.Slots-1 && s.Gap > 0 {
			gaps = append(gaps, Range{Start: at, Stop: at + s.Gap})
			at += s.Gap
		}
	}

	if s.Reverse {
		for i, j := 0, len(ranges)-1; i < j; i, j = i+1, j-1 {
			ranges[i], ranges[j] = ranges[j], ranges[i]
		}
	}

	return Plan{Slots: ranges, Gaps: gaps}, nil
}

// End is the index after the strip's last LED.
func (s Strip) End() int { return s.First + s.LEDs }

// Overlaps reports whether two strips on the same controller share an LED.
func Overlaps(a, b Strip) bool {
	return a.First < b.End() && b.First < a.End()
}
