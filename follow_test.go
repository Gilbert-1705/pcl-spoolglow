package main

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/gilbert-1705/pcl-spoolglow/internal/store"
)

// paintedLEDs is the length of the strip the painter holds for a1.
func paintedLEDs(p *painter) int {
	p.mu.Lock()
	defer p.mu.Unlock()

	if st, ok := p.strips["a1"]; ok {
		return st.printer.LEDs
	}

	return 0
}

func saveLEDs(t *testing.T, s *service, leds int) {
	t.Helper()

	w := call(t, s, "ann", http.MethodPut, "/printers/a1", fmt.Sprintf(`{"controller":1,"leds":%d}`, leds))
	if w.Code != http.StatusOK {
		t.Fatalf("saving %d LEDs: status %d, body %s", leds, w.Code, w.Body)
	}
}

func waitForLEDs(t *testing.T, p *painter, want int) {
	t.Helper()

	for deadline := time.Now().Add(5 * time.Second); paintedLEDs(p) != want; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the strip shows %d LEDs, want the last save with %d", paintedLEDs(p), want)
		}
	}
}

// A repaint that has read the strips and is then held up must not replace
// what a later save painted.
func TestAnOlderRepaintDoesNotReplaceANewerOne(t *testing.T) {
	s, _ := testService(t)
	saveLEDs(t, s, 20)
	waitForLEDs(t, s.painter, 20)

	read, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})

	go func() {
		defer close(done)

		s.painter.follow(context.Background(), func() []store.Printer {
			old := s.store.Printers()
			close(read)
			<-release

			return old
		})
	}()

	<-read
	// The answer does not wait for the repaint that is held up.
	saveLEDs(t, s, 30)
	// Give the save's own repaint the time to overtake, if it could.
	time.Sleep(50 * time.Millisecond)
	close(release)
	<-done

	waitForLEDs(t, s.painter, 30)
	time.Sleep(20 * time.Millisecond)

	if got := paintedLEDs(s.painter); got != 30 {
		t.Fatalf("the strip shows %d LEDs, want the last save with 30", got)
	}
}

// Of saves in quick succession the last one is painted.
func TestTheLastOfQuickSavesIsPainted(t *testing.T) {
	s, _ := testService(t)

	for i := range 50 {
		saveLEDs(t, s, 20+i%2)
		saveLEDs(t, s, 40+i%2)
		waitForLEDs(t, s.painter, 40+i%2)
	}
}
