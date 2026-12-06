package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strconv"
	"sync"
	"testing"

	"github.com/prusa3d/prusa-connect/sdk/busapi"
	"github.com/prusa3d/prusa-connect/sdk/connectorapi"
	"github.com/prusa3d/prusa-connect/sdk/deviceapi"
	"github.com/prusa3d/prusa-connect/sdk/event"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// mmuState is the state tree of a printer with one head and a five-slot MMU,
// with slot active (counted from 1) loaded, or none for 0.
func mmuState(active int) map[string]json.RawMessage {
	state := map[string]json.RawMessage{
		connectorapi.ToolPath("0", connectorapi.ToolType):        json.RawMessage(`"` + connectorapi.ToolTypeHead + `"`),
		connectorapi.ToolPath("0", connectorapi.FeederSlotCount): json.RawMessage(`5`),
	}

	for k := range 5 {
		slot := connectorapi.HeadID(0).Slot(k)
		state[connectorapi.ToolPath(slot, connectorapi.ToolType)] = json.RawMessage(`"` + connectorapi.ToolTypeFeederSlot + `"`)
		state[connectorapi.ToolPath(slot, connectorapi.ToolActive)] = json.RawMessage(strconv.FormatBool(k+1 == active))
	}

	return state
}

func TestReadSpools(t *testing.T) {
	for active := range 6 {
		got := readSpools(connectorapi.ReadTools(mmuState(active)))
		if got.Active != active {
			t.Errorf("slot %d loaded, read %d", active, got.Active)
		}
	}
}

func TestReadSpoolsColour(t *testing.T) {
	state := mmuState(3)
	state[connectorapi.ToolPath("0.2", connectorapi.MaterialColor)] = json.RawMessage(`"#00ff00"`)

	if got := readSpools(connectorapi.ReadTools(state)); got.Active != 3 || got.Color != "#00ff00" {
		t.Fatalf("read %+v, want slot 3 in #00ff00", got)
	}
}

func TestReadSpoolsWithoutMMU(t *testing.T) {
	state := map[string]json.RawMessage{
		connectorapi.ToolPath("0", connectorapi.ToolType): json.RawMessage(`"` + connectorapi.ToolTypeHead + `"`),
	}

	if got := readSpools(connectorapi.ReadTools(state)); got.Active != 0 {
		t.Fatalf("a printer without MMU reads slot %d", got.Active)
	}
}

// A slot the tree only holds partly still has its own number.
func TestReadSpoolsSparseTree(t *testing.T) {
	state := map[string]json.RawMessage{
		connectorapi.ToolPath("0", connectorapi.ToolType):        json.RawMessage(`"` + connectorapi.ToolTypeHead + `"`),
		connectorapi.ToolPath("0", connectorapi.FeederSlotCount): json.RawMessage(`5`),
		connectorapi.ToolPath("0.3", connectorapi.ToolType):      json.RawMessage(`"` + connectorapi.ToolTypeFeederSlot + `"`),
		connectorapi.ToolPath("0.3", connectorapi.ToolActive):    json.RawMessage(`true`),
	}

	if got := readSpools(connectorapi.ReadTools(state)); got.Active != 4 {
		t.Fatalf("slot 0.3 is active, read %d, want 4", got.Active)
	}
}

type fakeDevices struct {
	mu      sync.Mutex
	devices map[string]deviceapi.Device
}

func (f *fakeDevices) List(context.Context, deviceapi.ListParams) (deviceapi.Page, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	page := deviceapi.Page{}
	for _, d := range f.devices {
		page.Items = append(page.Items, d)
	}

	page.Total = len(page.Items)

	return page, nil
}

func (f *fakeDevices) Get(_ context.Context, p deviceapi.GetParams) (deviceapi.Device, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	d, ok := f.devices[p.ID]
	if !ok {
		return deviceapi.Device{}, deviceapi.ErrNoDevice
	}

	return d, nil
}

func sample(t *testing.T, id, path string, value any) json.RawMessage {
	t.Helper()

	data, _ := json.Marshal(map[string]any{"path": path, "value": value})
	raw, err := json.Marshal(event.Envelope{Type: event.TypeDeviceTelemetrySampled, Subject: "device:" + id, Data: data})
	if err != nil {
		t.Fatal(err)
	}

	return raw
}

// The follower reads the printers, then applies a window that moves the
// MMU from slot 2 to slot 4.
func TestFollowerSlotChange(t *testing.T) {
	store := &fakeDevices{devices: map[string]deviceapi.Device{
		"p1": {ID: "p1", Name: "Printer A", Connected: true, State: mmuState(2)},
	}}

	var seen []int

	show := func(_ context.Context, d deviceapi.Device, s spools) {
		if d.ID == "p1" {
			seen = append(seen, s.Active)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	subscribe := func(ctx context.Context, _ busapi.SubscribeParams, onWindow func(busapi.Window) error) error {
		if err := onWindow(busapi.Window{Cursor: "c1"}); err != nil {
			return err
		}

		err := onWindow(busapi.Window{Cursor: "c2", Telemetry: []json.RawMessage{
			sample(t, "p1", connectorapi.ToolPath("0.1", connectorapi.ToolActive), false),
			sample(t, "p1", connectorapi.ToolPath("0.3", connectorapi.ToolActive), true),
			// A temperature reading changes no slot and paints nothing.
			sample(t, "p1", connectorapi.ToolPath("0", connectorapi.NozzleTemp), 215),
		}})

		cancel()

		return err
	}

	f := newFollower(store, subscribe, show, quiet())
	f.run(ctx)

	// reload, the resync of the first window, then the change.
	want := []int{2, 2, 4}
	if len(seen) != len(want) {
		t.Fatalf("painted %v, want %v", seen, want)
	}

	for i := range want {
		if seen[i] != want[i] {
			t.Fatalf("painted %v, want %v", seen, want)
		}
	}

	if f.cursor != "c2" {
		t.Fatalf("cursor %q, want c2", f.cursor)
	}
}

func TestIsToolPath(t *testing.T) {
	for path, want := range map[string]bool{
		connectorapi.ToolPath("0.1", connectorapi.ToolActive):    true,
		connectorapi.ToolPath("0.1", connectorapi.MaterialColor): true,
		connectorapi.ToolPath("0", connectorapi.NozzleTemp):      false,
		connectorapi.ToolPath("0", connectorapi.PrintFanRPM):     false,
		connectorapi.GCodeToolMapPath(2):                         true,
		"/state":                                                 false,
		"/temperature/bed":                                       false,
	} {
		if got := isToolPath(path); got != want {
			t.Errorf("isToolPath(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestDeviceOfSubject(t *testing.T) {
	if id, ok := deviceOfSubject("device:abc"); !ok || id != "abc" {
		t.Errorf("device:abc read as %q, %v", id, ok)
	}

	for _, bad := range []string{"", "device:", "job:abc", "abc"} {
		if _, ok := deviceOfSubject(bad); ok {
			t.Errorf("%q read as a device", bad)
		}
	}
}
