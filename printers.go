package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/busapi"
	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/deviceapi"
	"github.com/prusa3d/prusa-connect/sdk/event"
)

// The wait before the stream is opened again after it failed. It doubles
// after each failure up to the ceiling.
const (
	firstRetry = time.Second
	lastRetry  = 30 * time.Second
)

// devices is the part of the host's device API the module reads.
type devices interface {
	List(ctx context.Context, params deviceapi.ListParams) (deviceapi.Page, error)
	Get(ctx context.Context, params deviceapi.GetParams) (deviceapi.Device, error)
}

// subscribeFunc opens the host's event stream, as busapi.Subscribe does.
type subscribeFunc func(ctx context.Context, params busapi.SubscribeParams, onWindow func(busapi.Window) error) error

// spools is what the module needs to know about one printer's MMU.
type spools struct {
	// Active is the loaded slot counted from 1, and 0 when none is loaded
	// or the printer has no MMU.
	Active int
	// Color is the filament colour the printer reports for the active
	// slot, #rrggbb or #rrggbbaa, and empty when it reports none.
	Color string
}

// readSpools reads the active MMU slot out of a printer's tool tree. The
// first head with a feeder is the head in front of the MMU. Slot <head>.<k>
// is slot k+1 on the MMU, whether or not the tree holds the other slots.
func readSpools(tree connectorapi.ToolTree) spools {
	for _, head := range tree.Heads() {
		if !tree.Tools[head].HasFeeder() {
			continue
		}

		for _, slot := range tree.Slots(head) {
			if !tree.IsActive(slot) {
				continue
			}

			k, err := strconv.Atoi(strings.TrimPrefix(string(slot), string(head)+"."))
			if err != nil || k < 0 {
				continue
			}

			out := spools{Active: k + 1}
			if tool := tree.Tools[slot]; tool != nil && tool.Reported != nil {
				out.Color = tool.Reported.ColorRGBA
			}

			return out
		}

		return spools{}
	}

	return spools{}
}

// follower keeps the state tree of every printer current and tells the
// painter when the spools of one changed.
type follower struct {
	devices   devices
	subscribe subscribeFunc
	show      func(ctx context.Context, d deviceapi.Device, s spools)
	log       *slog.Logger

	mu       sync.Mutex
	printers map[string]deviceapi.Device
	cursor   string
}

func newFollower(d devices, sub subscribeFunc, show func(context.Context, deviceapi.Device, spools), log *slog.Logger) *follower {
	return &follower{devices: d, subscribe: sub, show: show, log: log, printers: map[string]deviceapi.Device{}}
}

// run lists the printers and then follows the event stream until ctx ends.
// A failed listing or stream is retried after a wait.
func (f *follower) run(ctx context.Context) {
	params := busapi.SubscribeParams{Types: []string{
		event.TypeDeviceTelemetrySampled, event.TypeDevicePresenceChanged, event.TypeDeviceRecordChanged,
	}}

	for wait := firstRetry; ; {
		received := false

		err := f.reload(ctx)
		if err == nil {
			params.Resume = f.cursor
			err = f.subscribe(ctx, params, func(w busapi.Window) error {
				// The host sends no snapshot when a stream opens: the first
				// window reads every printer again so no change is missed.
				w.Resync = w.Resync || !received
				received = true

				return f.window(ctx, w)
			})
		}

		if received {
			wait = firstRetry
		}

		if ctx.Err() != nil {
			return
		}

		f.log.WarnContext(ctx, "following the printers failed, trying again", "error", err, "wait", wait)

		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}

		wait = min(2*wait, lastRetry)
	}
}

// reload reads every printer and shows its spools.
func (f *follower) reload(ctx context.Context) error {
	listed := map[string]deviceapi.Device{}

	for offset := 0; ; {
		page, err := f.devices.List(ctx, deviceapi.ListParams{Limit: deviceapi.MaxPageLimit, Offset: offset})
		if err != nil {
			return fmt.Errorf("list the printers: %w", err)
		}

		for _, d := range page.Items {
			listed[d.ID] = d
		}

		offset += len(page.Items)
		if len(page.Items) == 0 || offset >= page.Total {
			break
		}
	}

	f.mu.Lock()
	f.printers = listed
	f.mu.Unlock()

	for _, d := range listed {
		f.show(ctx, d, readSpools(connectorapi.ReadTools(d.State)))
	}

	return nil
}

// window applies one window of the stream: telemetry changes paths of a
// printer's state, any other event reads its printer again.
func (f *follower) window(ctx context.Context, w busapi.Window) error {
	if w.Resync {
		if err := f.reload(ctx); err != nil {
			return err
		}
	}

	changed := map[string]bool{}

	f.mu.Lock()
	for _, raw := range w.Telemetry {
		id, path, value, ok := parseSample(raw)
		if !ok {
			continue
		}

		d, held := f.printers[id]
		if !held {
			continue
		}

		setPath(&d, path, value)
		f.printers[id] = d

		if isToolPath(path) {
			changed[id] = true
		}
	}
	f.mu.Unlock()

	for _, raw := range w.Events {
		id, ok := subjectDevice(raw)
		if !ok {
			continue
		}

		d, err := f.devices.Get(ctx, deviceapi.GetParams{ID: id})
		if errors.Is(err, deviceapi.ErrNoDevice) || err == nil && d.Retired {
			f.mu.Lock()
			delete(f.printers, id)
			f.mu.Unlock()

			continue
		}

		if err != nil {
			return fmt.Errorf("read a printer: %w", err)
		}

		f.mu.Lock()
		f.printers[id] = d
		f.mu.Unlock()

		changed[id] = true
	}

	for id := range changed {
		f.mu.Lock()
		d, held := f.printers[id]
		f.mu.Unlock()

		if held {
			f.show(ctx, d, readSpools(connectorapi.ReadTools(d.State)))
		}
	}

	f.cursor = w.Cursor

	return nil
}

// isToolPath reports whether a state path belongs to the tool tree, the only
// part the module reads. Temperatures and fans of tools change every few
// seconds and do not change which slot is active.
func isToolPath(path string) bool {
	_, member, ok := connectorapi.SplitToolPath(path)
	if ok {
		switch member {
		case connectorapi.NozzleTemp, connectorapi.NozzleTargetTemp,
			connectorapi.PrintFanRPM, connectorapi.HeatbreakFanRPM:
			return false
		}

		return true
	}

	_, mapped := connectorapi.SplitGCodeToolMapPath(path)

	return mapped
}

// parseSample reads one telemetry envelope: the printer, the path and the
// value.
func parseSample(raw json.RawMessage) (id, path string, value json.RawMessage, ok bool) {
	var envelope event.Envelope
	if json.Unmarshal(raw, &envelope) != nil || envelope.Type != event.TypeDeviceTelemetrySampled {
		return "", "", nil, false
	}

	var sample struct {
		Path  string          `json:"path"`
		Value json.RawMessage `json:"value"`
	}
	if json.Unmarshal(envelope.Data, &sample) != nil || sample.Path == "" {
		return "", "", nil, false
	}

	id, ok = deviceOfSubject(envelope.Subject)

	return id, sample.Path, sample.Value, ok
}

// subjectDevice reads the printer an envelope is about.
func subjectDevice(raw json.RawMessage) (string, bool) {
	var envelope event.Envelope
	if json.Unmarshal(raw, &envelope) != nil {
		return "", false
	}

	return deviceOfSubject(envelope.Subject)
}

// deviceOfSubject reads the id out of a subject of the form device:<id>.
func deviceOfSubject(subject string) (string, bool) {
	id, found := strings.CutPrefix(subject, "device:")

	return id, found && id != ""
}

// setPath sets one path of a printer's state, and removes it for null.
func setPath(d *deviceapi.Device, path string, value json.RawMessage) {
	if d.State == nil {
		d.State = map[string]json.RawMessage{}
	}

	if len(value) == 0 || string(value) == "null" {
		delete(d.State, path)

		return
	}

	d.State[path] = value
}
