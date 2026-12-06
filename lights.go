package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/gilbert-1705/pcl-spoolglow/internal/config"
	"github.com/gilbert-1705/pcl-spoolglow/internal/layout"
	"github.com/gilbert-1705/pcl-spoolglow/internal/store"
	"github.com/gilbert-1705/pcl-spoolglow/internal/wled"
)

// pulseEvery is half a pulse of the active slot while the MMU changes
// filament, and how often a test that ran out is noticed.
const pulseEvery = 600 * time.Millisecond

// testFor is how long the test button lights a slot.
const testFor = 5 * time.Second

// errNotAssigned is answered for a printer that has no strip.
var errNotAssigned = errors.New("this printer has no LED strip assigned")

// sender is the part of the WLED client the painter uses, so a test can
// stand in a fake.
type sender interface {
	Send(ctx context.Context, endpoint string, body []byte) error
}

// painter paints each assigned printer's strip.
type painter struct {
	cfg    config.Checked
	client sender
	log    *slog.Logger
	now    func() time.Time

	mu     sync.Mutex
	strips map[string]*strip // by device ID
	phase  bool              // the low half of a pulse

	// sending counts the strips that have a sender running, so a test can
	// wait until everything queued has gone out.
	sending sync.WaitGroup
}

// strip is what the painter knows and last did for one printer.
type strip struct {
	printer  store.Printer
	plan     layout.Plan
	endpoint string

	spools     spools
	lastActive int // the slot loaded before the MMU started a command

	testSlot  int
	testUntil time.Time

	// want is the last body queued for the strip, body the last one the
	// controller took.
	want    []byte
	body    []byte
	failed  bool
	lastErr string

	// pending is the next body to send while a sender runs for the strip.
	// Requests are never sent under mu: a controller that does not answer
	// holds up only its own strip, not the others or the routes.
	pending []byte
	busy    bool
}

func newPainter(cfg config.Checked, client sender, log *slog.Logger) *painter {
	return &painter{cfg: cfg, client: client, log: log, now: time.Now, strips: map[string]*strip{}}
}

// assign replaces the printers the painter paints. A printer that lost its
// strip gets its LEDs switched off; every other strip is painted again.
func (p *painter) assign(ctx context.Context, printers []store.Printer) {
	p.mu.Lock()
	defer p.mu.Unlock()

	next := make(map[string]*strip, len(printers))

	for _, pr := range printers {
		endpoint, ok := p.cfg.Endpoint(pr.Controller)
		if !ok {
			continue
		}

		plan, err := pr.Strip().Cut()
		if err != nil {
			continue
		}

		st := &strip{printer: pr, plan: plan, endpoint: endpoint}
		if old, held := p.strips[pr.DeviceID]; held {
			st.spools, st.lastActive = old.spools, old.lastActive
		}

		next[pr.DeviceID] = st
	}

	for id, old := range p.strips {
		if _, kept := next[id]; kept {
			continue
		}

		dark := wled.Scene{Plan: old.plan, ActiveColor: wled.Off, Idle: wled.Off, Gap: wled.Off}
		if body, err := wled.Body(dark, p.cfg.Look.Brightness); err == nil {
			p.queue(ctx, old, body)
		}
	}

	p.strips = next

	for _, st := range p.strips {
		p.paint(ctx, st, true)
	}
}

// show takes the spools of one printer and paints its strip if it changed.
func (p *painter) show(ctx context.Context, deviceID string, s spools) {
	p.mu.Lock()
	defer p.mu.Unlock()

	st, ok := p.strips[deviceID]
	if !ok {
		return
	}

	if s.Active > 0 && !s.Busy {
		st.lastActive = s.Active
	}

	st.spools = s
	p.paint(ctx, st, false)
}

// test lights one slot of a printer's strip in the active colour for a few
// seconds, so the layout can be checked at the printer.
func (p *painter) test(ctx context.Context, deviceID string, slot int) error {
	p.mu.Lock()

	st, ok := p.strips[deviceID]
	if !ok {
		p.mu.Unlock()

		return errNotAssigned
	}

	if slot < 1 || slot > len(st.plan.Slots) {
		p.mu.Unlock()

		return errors.New("there is no such slot")
	}

	st.testSlot, st.testUntil = slot, p.now().Add(testFor)
	p.paint(ctx, st, true)
	p.mu.Unlock()

	// The answer waits for this strip's sender, never for another strip.
	deadline := time.Now().Add(3 * wled.Timeout)

	for {
		p.mu.Lock()
		done, failed, reason := !st.busy, st.failed, st.lastErr
		p.mu.Unlock()

		if done {
			if failed {
				return errors.New(reason)
			}

			return nil
		}

		if time.Now().After(deadline) || ctx.Err() != nil {
			return errors.New("the LED controller did not answer in time")
		}

		time.Sleep(20 * time.Millisecond)
	}
}

// scene is what a strip shows now.
func (p *painter) scene(st *strip) wled.Scene {
	look := p.cfg.Look
	s := st.spools

	idle := look.Idle
	if look.FollowChamber && s.Chamber >= 0 {
		// The idle slots dim with the chamber light; the active slot stays
		// as bright as the strip's brightness says, so it is always seen.
		idle = idle.Scaled(uint8(s.Chamber * 255 / 100))
	}

	testing := st.testSlot > 0 && p.now().Before(st.testUntil)

	if look.FinishedOn && s.State == stateFinished && !testing {
		// After a print the whole strip shows the finished colour until the
		// printer leaves that state.
		return wled.Scene{Plan: st.plan, ActiveColor: look.Finished, Idle: look.Finished, Gap: look.Gap}
	}

	active, color, dim := s.Active, look.Active, false

	if look.FilamentColor && s.Color != "" {
		if c, err := config.ParseColor(s.Color); err == nil && c != wled.Off {
			color = c
		}
	}

	if s.Busy {
		// While the MMU works, the slot it is going to pulses when the
		// printer names it; otherwise the slot that was loaded pulses.
		dim = p.phase
		if s.Target > 0 {
			active, color = s.Target, look.Active
		} else if active == 0 {
			active = st.lastActive
		}
	}

	if testing {
		active, color, dim = st.testSlot, look.Active, false
	}

	if active > len(st.plan.Slots) {
		active = 0
	}

	return wled.Scene{Plan: st.plan, Active: active, ActiveColor: color, Dim: dim, Idle: idle, Gap: look.Gap}
}

// paint sends a strip's scene unless the controller already shows it. The
// caller holds p.mu.
func (p *painter) paint(ctx context.Context, st *strip, always bool) {
	body, err := wled.Body(p.scene(st), p.cfg.Look.Brightness)
	if err != nil {
		p.log.ErrorContext(ctx, "the colours could not be written", "printer", st.printer.DeviceID, "error", err)

		return
	}

	if !always && !st.failed && bytes.Equal(body, st.want) {
		return
	}

	st.want = body
	p.queue(ctx, st, body)
}

// queue hands body to the strip's sender and starts one if none runs. A
// newer body replaces one that has not gone out yet. p.mu is held.
func (p *painter) queue(ctx context.Context, st *strip, body []byte) {
	st.pending = body
	if st.busy {
		return
	}

	st.busy = true
	p.sending.Add(1)

	// The sender outlives a request that queued the body; it ends when
	// nothing is left to send.
	go p.drain(context.WithoutCancel(ctx), st)
}

// drain sends the strip's pending bodies, one at a time, until none is left.
func (p *painter) drain(ctx context.Context, st *strip) {
	defer p.sending.Done()

	for {
		p.mu.Lock()
		body := st.pending
		st.pending = nil

		if body == nil {
			st.busy = false
			p.mu.Unlock()

			return
		}

		endpoint := st.endpoint
		p.mu.Unlock()

		sendCtx, cancel := context.WithTimeout(ctx, wled.Timeout)
		err := p.client.Send(sendCtx, endpoint, body)
		cancel()

		p.mu.Lock()
		p.record(ctx, st, body, err)
		p.mu.Unlock()
	}
}

// record notes how a send went. p.mu is held.
func (p *painter) record(ctx context.Context, st *strip, body []byte, err error) {
	if err != nil {
		// One line when a controller stops answering, not one per refresh.
		if !st.failed {
			p.log.WarnContext(ctx, "the LED controller of a printer is not reachable",
				"printer", st.printer.DeviceID, "controller", st.printer.Controller, "error", err)
		}

		st.failed, st.lastErr = true, err.Error()

		return
	}

	if st.failed {
		p.log.InfoContext(ctx, "the LED controller of a printer answers again", "printer", st.printer.DeviceID)
	}

	st.body, st.failed, st.lastErr = body, false, ""
}

// settle waits until every queued body has gone out. Tests use it.
func (p *painter) settle() { p.sending.Wait() }

// tick runs half a pulse: strips whose MMU is busy and strips whose test
// ran out are painted.
func (p *painter) tick(ctx context.Context) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.phase = !p.phase

	for _, st := range p.strips {
		testEnded := st.testSlot > 0 && !p.now().Before(st.testUntil)
		if testEnded {
			st.testSlot = 0
		}

		if st.spools.Busy || testEnded {
			p.paint(ctx, st, false)
		}
	}
}

// refresh paints every strip again, because a controller that restarted
// has forgotten the colours.
func (p *painter) refresh(ctx context.Context) {
	p.mu.Lock()
	defer p.mu.Unlock()

	for _, st := range p.strips {
		p.paint(ctx, st, true)
	}
}

// run pulses and refreshes the strips until ctx ends.
func (p *painter) run(ctx context.Context) {
	pulse := time.NewTicker(pulseEvery)
	defer pulse.Stop()

	refresh := time.NewTicker(p.cfg.Look.Refresh)
	defer refresh.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-pulse.C:
			p.tick(ctx)
		case <-refresh.C:
			p.refresh(ctx)
		}
	}
}

// stripStatus is what the settings page shows about one printer's strip.
type stripStatus struct {
	Reachable bool   `json:"reachable"`
	Error     string `json:"error,omitempty"`
	Active    int    `json:"active"`
	Busy      bool   `json:"busy"`
}

// status answers the state of one printer's strip, and false for a printer
// without one.
func (p *painter) status(deviceID string) (stripStatus, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	st, ok := p.strips[deviceID]
	if !ok {
		return stripStatus{}, false
	}

	return stripStatus{
		Reachable: st.body != nil && !st.failed, Error: st.lastErr,
		Active: st.spools.Active, Busy: st.spools.Busy,
	}, true
}
