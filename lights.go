package main

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/deviceapi"

	"github.com/gilbert-1705/pcl-spoolglow/internal/config"
	"github.com/gilbert-1705/pcl-spoolglow/internal/wled"
)

// sender is the part of the WLED client the painter uses, so a test can
// stand in a fake.
type sender interface {
	Send(ctx context.Context, endpoint string, body []byte) error
}

// painter paints each configured printer's strip.
type painter struct {
	settings config.Checked
	client   sender
	log      *slog.Logger

	mu    sync.Mutex
	strip []stripState
}

// stripState is what the painter last did for one binding.
type stripState struct {
	scene  wled.Scene
	body   []byte
	failed bool
}

func newPainter(settings config.Checked, client sender, log *slog.Logger) *painter {
	p := &painter{settings: settings, client: client, log: log, strip: make([]stripState, len(settings.Bindings))}

	for i, b := range settings.Bindings {
		p.strip[i].scene = p.scene(b, spools{})
	}

	return p
}

// matches reports whether a binding names this printer, by its ID or by its
// name ignoring case.
func matches(b config.Binding, d deviceapi.Device) bool {
	return b.Printer == d.ID || d.Name != "" && strings.EqualFold(b.Printer, d.Name)
}

// scene is what a binding's strip shows for the spools of its printer.
func (p *painter) scene(b config.Binding, s spools) wled.Scene {
	look := p.settings.Look

	active := look.Active
	if look.FilamentColor && s.Color != "" {
		if c, err := config.ParseColor(s.Color); err == nil && c != wled.Off {
			active = c
		}
	}

	if s.Active > len(b.Plan.Slots) {
		s.Active = 0
	}

	return wled.Scene{Plan: b.Plan, Active: s.Active, ActiveColor: active, Idle: look.Idle, Gap: look.Gap}
}

// show paints the strips of a printer whose spools may have changed.
func (p *painter) show(ctx context.Context, d deviceapi.Device, s spools) {
	p.mu.Lock()
	defer p.mu.Unlock()

	for i, b := range p.settings.Bindings {
		if matches(b, d) {
			p.strip[i].scene = p.scene(b, s)
			p.paint(ctx, i, false)
		}
	}
}

// refresh paints every strip again, because a controller that restarted
// has forgotten the colours.
func (p *painter) refresh(ctx context.Context) {
	p.mu.Lock()
	defer p.mu.Unlock()

	for i := range p.settings.Bindings {
		p.paint(ctx, i, true)
	}
}

// run paints every strip once and then refreshes them until ctx ends.
func (p *painter) run(ctx context.Context) {
	p.refresh(ctx)

	ticker := time.NewTicker(p.settings.Look.Refresh)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.refresh(ctx)
		}
	}
}

// paint sends binding i's scene unless the controller already shows it.
// The caller holds p.mu.
func (p *painter) paint(ctx context.Context, i int, always bool) {
	b, st := p.settings.Bindings[i], &p.strip[i]

	body, err := wled.Body(st.scene, p.settings.Look.Brightness)
	if err != nil {
		p.log.ErrorContext(ctx, "the colours could not be written", "printer", b.Printer, "error", err)

		return
	}

	if !always && !st.failed && bytes.Equal(body, st.body) {
		return
	}

	sendCtx, cancel := context.WithTimeout(ctx, wled.Timeout)
	err = p.client.Send(sendCtx, b.Endpoint, body)
	cancel()

	if err != nil {
		// One line when a controller stops answering, not one per refresh.
		if !st.failed {
			p.log.WarnContext(ctx, "the LED controller of a printer is not reachable", "printer", b.Printer, "error", err)
		}

		st.failed = true

		return
	}

	if st.failed {
		p.log.InfoContext(ctx, "the LED controller of a printer answers again", "printer", b.Printer)
	}

	st.body, st.failed = body, false
}
