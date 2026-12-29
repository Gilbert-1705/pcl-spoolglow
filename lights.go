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

// errNoSlot is answered for a slot the printer's strip does not have.
var errNoSlot = errors.New("there is no such slot")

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

	// order makes reading the saved printers and assigning them one step,
	// see follow. It is taken before mu and never while mu is held.
	order sync.Mutex

	mu     sync.Mutex
	strips map[string]*strip // by device ID
	phase  bool              // the low half of a pulse

	// lines holds one queue per controller. A controller gets one request
	// at a time, in the order they were queued: WLED refuses a second JSON
	// request while it handles one, and switching old LEDs off must arrive
	// before the new colours.
	lines map[string]*line // by endpoint

	// sending counts the controllers that have a sender running, so a test
	// can wait until everything queued has gone out.
	sending sync.WaitGroup
}

// line is the queue of one controller: each strip at most once, holding
// only its newest body.
type line struct {
	strips []*strip
	busy   bool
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

	// pending is the next body to send, queued is set while the strip waits
	// in its controller's line and sending while its body goes out.
	// Requests are never sent under mu: a controller that does not answer
	// holds up only its own strips, not the others or the routes.
	pending []byte
	queued  bool
	sending bool
}

func newPainter(cfg config.Checked, client sender, log *slog.Logger) *painter {
	return &painter{
		cfg: cfg, client: client, log: log, now: time.Now,
		strips: map[string]*strip{}, lines: map[string]*line{},
	}
}

// follow assigns the printers saved answers. Reading and assigning are one
// step: of two calls at the same time the later one also reads later, so an
// older state never replaces a newer one.
func (p *painter) follow(ctx context.Context, saved func() []store.Printer) {
	p.order.Lock()
	defer p.order.Unlock()

	p.assign(ctx, saved())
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

		if old, held := p.strips[pr.DeviceID]; held && old.printer == pr && old.endpoint == endpoint {
			next[pr.DeviceID] = old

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

	// A strip that was removed, moved to another controller or cut
	// differently has its old LEDs switched off first. On the same
	// controller that goes out before the new colours.
	for id, old := range p.strips {
		if next[id] == old {
			continue
		}

		dark := wled.Scene{Plan: old.plan, ActiveColor: wled.Off, Idle: wled.Off, Gap: wled.Off}
		if body, err := wled.Body(dark, p.cfg.Look.Brightness); err == nil {
			p.queue(ctx, old, body)
		}
	}

	before := p.strips
	p.strips = next

	// New and changed strips are painted; unchanged ones only if their
	// colours are due.
	for id, st := range p.strips {
		p.paint(ctx, st, before[id] != st)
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

		return errNoSlot
	}

	st.testSlot, st.testUntil = slot, p.now().Add(testFor)
	p.paint(ctx, st, true)
	p.mu.Unlock()

	// The answer waits for this strip's body, never for another controller.
	deadline := time.Now().Add(3 * wled.Timeout)

	for {
		p.mu.Lock()
		done, failed, reason := !st.queued && !st.sending, st.failed, st.lastErr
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

// queue hands body to the strip's controller and starts its sender if none
// runs. A newer body replaces one that has not gone out yet and keeps its
// place in the line. p.mu is held.
func (p *painter) queue(ctx context.Context, st *strip, body []byte) {
	st.pending = body

	l := p.lines[st.endpoint]
	if l == nil {
		l = &line{}
		p.lines[st.endpoint] = l
	}

	if !st.queued {
		st.queued = true
		l.strips = append(l.strips, st)
	}

	if l.busy {
		return
	}

	l.busy = true
	p.sending.Add(1)

	// The sender outlives a request that queued the body; it ends when
	// nothing is left to send.
	go p.drain(context.WithoutCancel(ctx), st.endpoint, l)
}

// drain sends one controller's queued bodies, one at a time and in order,
// until none is left.
func (p *painter) drain(ctx context.Context, endpoint string, l *line) {
	defer p.sending.Done()

	for {
		p.mu.Lock()
		if len(l.strips) == 0 {
			l.busy = false
			p.mu.Unlock()

			return
		}

		st := l.strips[0]
		l.strips = l.strips[1:]
		body := st.pending
		st.pending, st.queued, st.sending = nil, false, true
		p.mu.Unlock()

		sendCtx, cancel := context.WithTimeout(ctx, wled.Timeout)
		err := p.client.Send(sendCtx, endpoint, body)
		cancel()

		p.mu.Lock()
		st.sending = false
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
