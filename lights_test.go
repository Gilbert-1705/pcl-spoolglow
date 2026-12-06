package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gilbert-1705/pcl-spoolglow/internal/config"
	"github.com/gilbert-1705/pcl-spoolglow/internal/store"
)

type fakeSender struct {
	mu   sync.Mutex
	sent map[string][]string
	fail bool

	// settle waits for the painter's senders before the sends are read.
	settle func()
	// block holds every send to this endpoint until the channel closes.
	block     string
	unblocked chan struct{}

	// inFlight and most count the sends that run at the same time.
	inFlight, most map[string]int
}

func (f *fakeSender) Send(ctx context.Context, endpoint string, body []byte) error {
	f.mu.Lock()
	block, unblocked := f.block, f.unblocked

	if f.inFlight == nil {
		f.inFlight, f.most = map[string]int{}, map[string]int{}
	}

	f.inFlight[endpoint]++
	f.most[endpoint] = max(f.most[endpoint], f.inFlight[endpoint])
	f.mu.Unlock()

	defer func() {
		f.mu.Lock()
		f.inFlight[endpoint]--
		f.mu.Unlock()
	}()

	// Give a second request to the same controller the chance to overlap.
	time.Sleep(time.Millisecond)

	if endpoint == block && unblocked != nil {
		select {
		case <-unblocked:
		case <-ctx.Done():
			return ctx.Err()
		}
	}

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

func (f *fakeSender) last(endpoint string) string {
	if f.settle != nil {
		f.settle()
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	all := f.sent[endpoint]
	if len(all) == 0 {
		return ""
	}

	return all[len(all)-1]
}

func (f *fakeSender) count(endpoint string) int {
	if f.settle != nil {
		f.settle()
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.sent[endpoint])
}

func checked(t *testing.T) config.Checked {
	t.Helper()

	s := config.Settings{
		Controller1: "http://a.example", Controller2: "http://b.example",
		Brightness: 100, IdleColor: config.IdleWhite, IdleBrightness: 40, White: config.WhiteChannel,
		FollowChamber: true, ActiveColor: "#FF0000", FilamentColor: true,
		FinishedColor: "#00FF00", Refresh: "30s",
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

// twoPrinters assigns printer a1 (10 LEDs, controller 1) and b2 (5 LEDs,
// controller 2) and forgets what the first paint sent.
func twoPrinters(t *testing.T) (*painter, *fakeSender) {
	t.Helper()

	out := &fakeSender{}
	p := newPainter(checked(t), out, quiet())
	out.settle = p.settle
	p.assign(context.Background(), []store.Printer{
		{DeviceID: "a1", Controller: 1, LEDs: 10},
		{DeviceID: "b2", Controller: 2, LEDs: 5},
	})

	p.settle()
	out.sent = nil

	return p, out
}

func TestAssignPaintsEveryStrip(t *testing.T) {
	out := &fakeSender{}
	p := newPainter(checked(t), out, quiet())
	out.settle = p.settle
	p.assign(context.Background(), []store.Printer{
		{DeviceID: "a1", Controller: 1, LEDs: 10},
		{DeviceID: "zz", Controller: 7, LEDs: 10}, // controller 7 is not set
	})

	if out.count(endpointA) != 1 || len(out.sent) != 1 {
		t.Fatalf("sent %v", out.sent)
	}
}

func TestShowMatchesByID(t *testing.T) {
	p, out := twoPrinters(t)

	p.show(context.Background(), "a1", spools{Chamber: -1, Fitted: true, Active: 2})
	p.show(context.Background(), "nobody", spools{Chamber: -1, Fitted: true, Active: 1})

	// Ten LEDs, five slots: slot 2 is LEDs 2 and 3.
	if !strings.Contains(out.last(endpointA), `2,4,[255,0,0,0]`) {
		t.Fatalf("slot 2 is not red: %s", out.last(endpointA))
	}

	if out.count(endpointB) != 0 {
		t.Fatalf("printer b2 was painted for another printer: %v", out.sent)
	}
}

func TestShowSkipsUnchanged(t *testing.T) {
	p, out := twoPrinters(t)

	p.show(context.Background(), "b2", spools{Chamber: -1, Active: 1})
	p.show(context.Background(), "b2", spools{Chamber: -1, Active: 1})

	if n := out.count(endpointB); n != 1 {
		t.Fatalf("the same scene was sent %d times", n)
	}

	p.refresh(context.Background())

	if n := out.count(endpointB); n != 2 {
		t.Fatalf("refresh sent %d bodies in all, want 2", n)
	}
}

func TestFilamentColour(t *testing.T) {
	p, out := twoPrinters(t)

	p.show(context.Background(), "b2", spools{Chamber: -1, Active: 3, Color: "#00ff0080"})

	if !strings.Contains(out.last(endpointB), `2,3,[0,255,0,0]`) {
		t.Fatalf("slot 3 is not in the filament colour: %s", out.last(endpointB))
	}
}

// While the MMU works, the slot that was loaded pulses, also when the
// printer reports no slot loaded in the middle of the change.
func TestBusyPulsesTheLoadedSlot(t *testing.T) {
	p, out := twoPrinters(t)
	ctx := context.Background()

	p.show(ctx, "a1", spools{Chamber: -1, Active: 4})
	p.show(ctx, "a1", spools{Chamber: -1, Active: 0, Busy: true})

	p.tick(ctx) // low half
	if !strings.Contains(out.last(endpointA), `6,8,[64,0,0,0]`) {
		t.Fatalf("slot 4 is not dimmed: %s", out.last(endpointA))
	}

	p.tick(ctx) // high half
	if !strings.Contains(out.last(endpointA), `6,8,[255,0,0,0]`) {
		t.Fatalf("slot 4 is not lit: %s", out.last(endpointA))
	}

	before := out.count(endpointA)
	p.show(ctx, "a1", spools{Chamber: -1, Active: 2})
	p.tick(ctx)
	p.tick(ctx)

	if n := out.count(endpointA) - before; n != 1 {
		t.Fatalf("after the change %d bodies were sent, want 1 (the new slot)", n)
	}
}

// A printer that names the target slot gets the target pulsing (variant c).
func TestBusyPulsesTheTarget(t *testing.T) {
	p, out := twoPrinters(t)
	ctx := context.Background()

	p.show(ctx, "a1", spools{Chamber: -1, Active: 1, Busy: true, Target: 5})
	p.tick(ctx)

	got := out.last(endpointA)
	if !strings.Contains(got, `8,10,[64,0,0,0]`) || strings.Contains(got, `0,2,[255,0,0,0]`) {
		t.Fatalf("slot 5 does not pulse or slot 1 stays lit: %s", got)
	}
}

func TestTestButton(t *testing.T) {
	p, out := twoPrinters(t)
	ctx := context.Background()
	now := time.Now()
	p.now = func() time.Time { return now }

	if err := p.test(ctx, "a1", 5); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out.last(endpointA), `8,10,[255,0,0,0]`) {
		t.Fatalf("slot 5 is not lit: %s", out.last(endpointA))
	}

	now = now.Add(testFor + time.Second)
	p.tick(ctx)

	if strings.Contains(out.last(endpointA), `[255,0,0,0]`) {
		t.Fatalf("the test did not end: %s", out.last(endpointA))
	}

	if err := p.test(ctx, "a1", 6); err == nil {
		t.Error("slot 6 was tested")
	}

	if err := p.test(ctx, "nobody", 1); !errors.Is(err, errNotAssigned) {
		t.Errorf("unassigned printer: %v", err)
	}
}

func TestUnassignedStripGoesDark(t *testing.T) {
	p, out := twoPrinters(t)

	p.assign(context.Background(), []store.Printer{{DeviceID: "a1", Controller: 1, LEDs: 10}})

	if got := out.last(endpointB); !strings.Contains(got, `0,1,[0,0,0,0]`) || strings.Contains(got, `[0,0,0,40]`) {
		t.Fatalf("the removed strip was not switched off: %s", got)
	}
}

func TestRetriesAfterFailure(t *testing.T) {
	p, out := twoPrinters(t)
	ctx := context.Background()

	out.mu.Lock()
	out.fail = true
	out.mu.Unlock()
	p.show(ctx, "b2", spools{Chamber: -1, Active: 1})
	p.settle()

	if st, _ := p.status("b2"); st.Reachable || st.Error == "" {
		t.Fatalf("status after a failure: %+v", st)
	}

	out.mu.Lock()
	out.fail = false
	out.mu.Unlock()
	p.show(ctx, "b2", spools{Chamber: -1, Active: 1})

	if n := out.count(endpointB); n != 1 {
		t.Fatalf("sent %d times after the controller came back, want 1", n)
	}

	if st, _ := p.status("b2"); !st.Reachable {
		t.Fatalf("status after recovery: %+v", st)
	}
}

func TestFinishedPaintsTheWholeStrip(t *testing.T) {
	p, out := twoPrinters(t)

	p.show(context.Background(), "a1", spools{Chamber: -1, Active: 2, State: "FINISHED"})

	got := out.last(endpointA)
	if strings.Count(got, `[0,255,0,0]`) != 5 {
		t.Fatalf("not every slot is green: %s", got)
	}

	p.show(context.Background(), "a1", spools{Chamber: -1, Active: 2, State: "IDLE"})

	if strings.Contains(out.last(endpointA), `[0,255,0,0]`) {
		t.Fatalf("the finished colour stayed: %s", out.last(endpointA))
	}
}

func TestIdleFollowsTheChamberLight(t *testing.T) {
	p, out := twoPrinters(t)

	p.show(context.Background(), "a1", spools{Chamber: 50, Active: 1})

	got := out.last(endpointA)
	if !strings.Contains(got, `2,4,[0,0,0,19]`) || !strings.Contains(got, `0,2,[255,0,0,0]`) {
		t.Fatalf("idle not at half or active not full: %s", got)
	}

	p.show(context.Background(), "a1", spools{Chamber: 0, Active: 1})

	got = out.last(endpointA)
	if !strings.Contains(got, `2,4,[0,0,0,0]`) || !strings.Contains(got, `0,2,[255,0,0,0]`) {
		t.Fatalf("chamber off: idle not dark or active gone: %s", got)
	}
}

func TestAControllerThatHangsHoldsUpOnlyItsStrip(t *testing.T) {
	p, out := twoPrinters(t)

	out.mu.Lock()
	out.block, out.unblocked = endpointA, make(chan struct{})
	out.mu.Unlock()

	start := time.Now()
	p.show(context.Background(), "a1", spools{Chamber: -1, Active: 1})
	p.show(context.Background(), "b2", spools{Chamber: -1, Active: 2})

	if _, ok := p.status("a1"); !ok || time.Since(start) > 500*time.Millisecond {
		t.Fatalf("show or status waited for the hanging controller (%v)", time.Since(start))
	}

	if err := p.test(context.Background(), "b2", 3); err != nil {
		t.Fatalf("testing b2 while a1 hangs: %v", err)
	}

	// Later bodies for the hanging strip replace each other; only the
	// newest goes out once it answers.
	p.show(context.Background(), "a1", spools{Chamber: -1, Active: 2})
	p.show(context.Background(), "a1", spools{Chamber: -1, Active: 3})
	close(out.unblocked)

	if n := out.count(endpointA); n != 2 || !strings.Contains(out.last(endpointA), `4,6,[255,0,0,0]`) {
		t.Fatalf("a1: %d sends, last %s", n, out.last(endpointA))
	}
}

func TestOneRequestAtATimePerController(t *testing.T) {
	out := &fakeSender{}
	p := newPainter(checked(t), out, quiet())
	out.settle = p.settle
	p.assign(context.Background(), []store.Printer{
		{DeviceID: "a1", Controller: 1, LEDs: 10},
		{DeviceID: "a2", Controller: 1, LEDs: 10, First: 10},
		{DeviceID: "a3", Controller: 1, LEDs: 10, First: 20},
	})

	for _, id := range []string{"a1", "a2", "a3"} {
		p.show(context.Background(), id, spools{Chamber: -1, Active: 2})
	}

	if n := out.count(endpointA); n < 3 {
		t.Fatalf("sent %d bodies, want at least 3", n)
	}

	out.mu.Lock()
	defer out.mu.Unlock()

	if out.most[endpointA] != 1 {
		t.Fatalf("%d requests ran at once on one controller, want 1", out.most[endpointA])
	}
}

func TestAChangedStripSwitchesItsOldLEDsOffFirst(t *testing.T) {
	p, out := twoPrinters(t)

	// a1 shrinks from 10 to 5 LEDs on the same controller.
	p.assign(context.Background(), []store.Printer{
		{DeviceID: "a1", Controller: 1, LEDs: 5},
		{DeviceID: "b2", Controller: 2, LEDs: 5},
	})

	out.settle()
	out.mu.Lock()
	sent := slices.Clone(out.sent[endpointA])
	others := len(out.sent[endpointB])
	out.mu.Unlock()

	if len(sent) != 2 || !strings.Contains(sent[0], `8,10,[0,0,0,0]`) || strings.Contains(sent[1], `8,10`) {
		t.Fatalf("want the old 10 LEDs dark, then the new 5: %q", sent)
	}

	if others != 0 {
		t.Fatalf("the unchanged strip b2 was painted again (%d sends)", others)
	}

	// a1 moves to controller 2 after b2: dark on controller 1, lit on 2.
	p.assign(context.Background(), []store.Printer{
		{DeviceID: "a1", Controller: 2, LEDs: 5, First: 5},
		{DeviceID: "b2", Controller: 2, LEDs: 5},
	})

	if !strings.Contains(out.last(endpointA), `0,1,[0,0,0,0]`) || strings.Contains(out.last(endpointA), `[0,0,0,40]`) {
		t.Fatalf("controller 1 still lights a1: %s", out.last(endpointA))
	}

	if !strings.Contains(out.last(endpointB), `5,6,`) {
		t.Fatalf("a1 is not lit on controller 2: %s", out.last(endpointB))
	}
}
