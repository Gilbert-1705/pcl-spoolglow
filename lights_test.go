package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/prusa3d/prusa-connect/sdk/deviceapi"

	"github.com/gilbert-1705/pcl-spoolglow/internal/config"
)

type fakeSender struct {
	mu   sync.Mutex
	sent map[string][]string
	fail bool
}

func (f *fakeSender) Send(_ context.Context, endpoint string, body []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.fail {
		return errors.New("unreachable")
	}

	if f.sent == nil {
		f.sent = map[string][]string{}
	}

	f.sent[endpoint] = append(f.sent[endpoint], string(body))

	return nil
}

func checked(t *testing.T) config.Checked {
	t.Helper()

	s := config.Settings{
		Printer1: "Printer A", Printer1WLED: "http://a.example", Printer1LEDs: 10,
		Printer2: "p2", Printer2WLED: "http://b.example", Printer2LEDs: 5,
		Brightness: 100, IdleWhite: 40, White: config.WhiteChannel,
		ActiveColor: "#FF0000", FilamentColor: true, Refresh: "30s",
	}

	c, err := s.Check()
	if err != nil {
		t.Fatal(err)
	}

	return c
}

const (
	endpointA = "http://a.example:80/json/state"
	endpointB = "http://b.example:80/json/state"
)

func TestPainterMatchesByNameAndID(t *testing.T) {
	out := &fakeSender{}
	p := newPainter(checked(t), out, quiet())

	p.show(context.Background(), deviceapi.Device{ID: "x1", Name: "printer a"}, spools{Active: 2})
	p.show(context.Background(), deviceapi.Device{ID: "p2", Name: "Other"}, spools{Active: 1})
	p.show(context.Background(), deviceapi.Device{ID: "zz", Name: "Unknown"}, spools{Active: 1})

	if len(out.sent[endpointA]) != 1 || len(out.sent[endpointB]) != 1 || len(out.sent) != 2 {
		t.Fatalf("sent %v", out.sent)
	}

	// Ten LEDs, five slots: slot 2 is LEDs 2 and 3.
	if !strings.Contains(out.sent[endpointA][0], `2,4,[255,0,0,0]`) {
		t.Fatalf("slot 2 is not red: %s", out.sent[endpointA][0])
	}
}

func TestPainterSkipsUnchanged(t *testing.T) {
	out := &fakeSender{}
	p := newPainter(checked(t), out, quiet())
	d := deviceapi.Device{ID: "p2"}

	p.show(context.Background(), d, spools{Active: 1})
	p.show(context.Background(), d, spools{Active: 1})

	if n := len(out.sent[endpointB]); n != 1 {
		t.Fatalf("the same scene was sent %d times", n)
	}

	p.refresh(context.Background())

	if n := len(out.sent[endpointB]); n != 2 {
		t.Fatalf("refresh sent %d bodies in all, want 2", n)
	}
}

func TestPainterFilamentColour(t *testing.T) {
	out := &fakeSender{}
	p := newPainter(checked(t), out, quiet())

	p.show(context.Background(), deviceapi.Device{ID: "p2"}, spools{Active: 3, Color: "#00ff0080"})

	if !strings.Contains(out.sent[endpointB][0], `2,3,[0,255,0,0]`) {
		t.Fatalf("slot 3 is not in the filament colour: %s", out.sent[endpointB][0])
	}
}

// A slot beyond the strip's slots lights nothing.
func TestPainterIgnoresUnknownSlot(t *testing.T) {
	out := &fakeSender{}
	p := newPainter(checked(t), out, quiet())

	p.show(context.Background(), deviceapi.Device{ID: "p2"}, spools{Active: 9})

	if strings.Contains(out.sent[endpointB][0], `[255,0,0,0]`) {
		t.Fatalf("an unknown slot was painted: %s", out.sent[endpointB][0])
	}
}

// After a failure the same scene is sent again on the next change.
func TestPainterRetriesAfterFailure(t *testing.T) {
	out := &fakeSender{fail: true}
	p := newPainter(checked(t), out, quiet())
	d := deviceapi.Device{ID: "p2"}

	p.show(context.Background(), d, spools{Active: 1})

	out.fail = false
	p.show(context.Background(), d, spools{Active: 1})

	if n := len(out.sent[endpointB]); n != 1 {
		t.Fatalf("sent %d times after the controller came back, want 1", n)
	}
}
