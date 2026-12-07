package layout

import (
	"errors"
	"math"
	"reflect"
	"testing"
)

func TestCutEvenly(t *testing.T) {
	plan, err := Strip{LEDs: 60, Slots: 5}.Cut()
	if err != nil {
		t.Fatal(err)
	}

	want := []Range{{0, 12}, {12, 24}, {24, 36}, {36, 48}, {48, 60}}
	if !reflect.DeepEqual(plan.Slots, want) {
		t.Fatalf("slots %v, want %v", plan.Slots, want)
	}

	if len(plan.Gaps) != 0 {
		t.Fatalf("gaps %v, want none", plan.Gaps)
	}
}

// A strip one LED short of a multiple: the first slots take the extra LEDs,
// and every LED belongs to exactly one slot.
func TestCutUneven(t *testing.T) {
	plan, err := Strip{LEDs: 59, Slots: 5}.Cut()
	if err != nil {
		t.Fatal(err)
	}

	want := []Range{{0, 12}, {12, 24}, {24, 36}, {36, 48}, {48, 59}}
	if !reflect.DeepEqual(plan.Slots, want) {
		t.Fatalf("slots %v, want %v", plan.Slots, want)
	}
}

func TestCutWithGapsAndOffset(t *testing.T) {
	plan, err := Strip{LEDs: 75, First: 10, Gap: 3, Slots: 5}.Cut()
	if err != nil {
		t.Fatal(err)
	}

	// 75 - 4*3 = 63 lit LEDs: 13, 13, 13, 12, 12.
	wantSlots := []Range{{10, 23}, {26, 39}, {42, 55}, {58, 70}, {73, 85}}
	wantGaps := []Range{{23, 26}, {39, 42}, {55, 58}, {70, 73}}

	if !reflect.DeepEqual(plan.Slots, wantSlots) {
		t.Fatalf("slots %v, want %v", plan.Slots, wantSlots)
	}

	if !reflect.DeepEqual(plan.Gaps, wantGaps) {
		t.Fatalf("gaps %v, want %v", plan.Gaps, wantGaps)
	}

	covered := 0
	for _, r := range append(plan.Slots, plan.Gaps...) {
		covered += r.Len()
	}

	if covered != 75 {
		t.Fatalf("slots and gaps cover %d LEDs, want 75", covered)
	}
}

func TestCutReverse(t *testing.T) {
	plan, err := Strip{LEDs: 60, Slots: 5, Reverse: true}.Cut()
	if err != nil {
		t.Fatal(err)
	}

	if plan.Slots[0] != (Range{48, 60}) || plan.Slots[4] != (Range{0, 12}) {
		t.Fatalf("slot 1 is %v and slot 5 is %v, want the far end first", plan.Slots[0], plan.Slots[4])
	}
}

func TestCheckRefuses(t *testing.T) {
	for name, s := range map[string]Strip{
		"no slots":       {LEDs: 60, Slots: 0},
		"too many slots": {LEDs: 60, Slots: MaxSlots + 1},
		"no LEDs":        {LEDs: 0, Slots: 5},
		"too many LEDs":  {LEDs: MaxLEDs + 1, Slots: 5},
		"negative first": {LEDs: 60, First: -1, Slots: 5},
		"first too far":  {LEDs: 60, First: MaxFirst + 1, Slots: 5},
		"negative gap":   {LEDs: 60, Gap: -1, Slots: 5},
		"gap too wide":   {LEDs: 60, Gap: MaxGap + 1, Slots: 5},
		// Gap*(Slots-1) wraps to -40, so without a bound 100 LEDs seem lit.
		"gap wraps, 5 slots": {LEDs: 60, Gap: 1<<62 - 10, Slots: 5},
		"gap wraps, 3 slots": {LEDs: 60, Gap: math.MaxInt - 19, Slots: 3},
		"gaps eat the LEDs":  {LEDs: 10, Gap: 2, Slots: 5},
	} {
		if _, err := s.Cut(); !errors.Is(err, ErrLayout) {
			t.Errorf("%s: err %v, want ErrLayout", name, err)
		}
	}
}

func TestOverlaps(t *testing.T) {
	a := Strip{LEDs: 59, Slots: 5}
	b := Strip{LEDs: 75, First: 59, Slots: 5}
	c := Strip{LEDs: 75, First: 58, Slots: 5}

	if Overlaps(a, b) {
		t.Error("neighbouring strips overlap")
	}

	if !Overlaps(a, c) {
		t.Error("strips sharing LED 58 do not overlap")
	}
}

// Every LED a plan uses lies on the printer's own strip, also at the widest
// gap allowed.
func TestCutStaysOnTheStrip(t *testing.T) {
	for _, s := range []Strip{
		{LEDs: MaxLEDs, First: MaxFirst, Gap: 0, Slots: MaxSlots},
		{LEDs: MaxLEDs, First: 7, Gap: (MaxLEDs - MaxSlots) / (MaxSlots - 1), Slots: MaxSlots},
		{LEDs: MaxLEDs, Gap: MaxGap - 2, Slots: 2},
		{LEDs: 59, First: 3, Gap: 2, Slots: 5, Reverse: true},
	} {
		plan, err := s.Cut()
		if err != nil {
			t.Fatalf("%+v: %v", s, err)
		}

		for _, r := range append(append([]Range{}, plan.Slots...), plan.Gaps...) {
			if r.Start < s.First || r.Stop > s.First+s.LEDs || r.Len() < 0 {
				t.Errorf("%+v: range %+v leaves the strip", s, r)
			}
		}
	}
}
