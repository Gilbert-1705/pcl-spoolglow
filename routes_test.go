package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prusa3d/prusa-connect/sdk/accessapi"
	"github.com/prusa3d/prusa-connect/sdk/deviceapi"
	"github.com/prusa3d/prusa-connect/sdk/routesapi"

	"github.com/gilbert-1705/pcl-spoolglow/internal/store"
)

// fakeAccess answers access.check from a fixed list of the printers each
// person may observe.
type fakeAccess struct {
	observes map[string][]string // person -> printers
	fail     bool
}

func (f *fakeAccess) Check(_ context.Context, params accessapi.CheckParams) (accessapi.Decision, error) {
	if f.fail {
		return accessapi.Decision{}, errors.New("the server could not answer")
	}

	if params.Action != actionObserve || params.ObjectType != objectDevice {
		return accessapi.Decision{}, nil
	}

	for _, id := range f.observes[params.Subject] {
		if id == params.ObjectID {
			return accessapi.Decision{Allowed: true}, nil
		}
	}

	return accessapi.Decision{}, nil
}

// knownDevices knows the printers that exist; any other is removed.
type knownDevices map[string]bool

func (f knownDevices) Get(_ context.Context, params deviceapi.GetParams) (deviceapi.Device, error) {
	if !f[params.ID] {
		return deviceapi.Device{}, deviceapi.ErrNoDevice
	}

	return deviceapi.Device{ID: params.ID}, nil
}

type fixedPrinters []printerInfo

func (f fixedPrinters) snapshot() []printerInfo { return f }

// testService has controllers 1 and 2, printers a1 and b2 with strips, and
// person "ann" who may observe only a1.
func testService(t *testing.T) (*service, *fakeSender) {
	t.Helper()

	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	cfg := checked(t)
	err = st.Replace([]store.Printer{
		{DeviceID: "a1", Controller: 1, LEDs: 10},
		{DeviceID: "b2", Controller: 2, LEDs: 5},
	}, func(n int) bool { _, ok := cfg.Endpoint(n); return ok })
	if err != nil {
		t.Fatal(err)
	}

	out := &fakeSender{}
	p := newPainter(cfg, out, quiet())
	out.settle = p.settle
	p.assign(context.Background(), st.Printers())
	p.settle()

	return &service{
		cfg: cfg, store: st, painter: p,
		follower: fixedPrinters{
			{ID: "a1", Name: "A", Connected: true, Spools: spools{Fitted: true, Active: 2, Chamber: -1}},
			{ID: "b2", Name: "B", Connected: true, Spools: spools{Fitted: true, Chamber: -1}},
		},
		access:  &fakeAccess{observes: map[string][]string{"ann": {"a1"}}},
		devices: knownDevices{"a1": true, "b2": true},
	}, out
}

func call(t *testing.T, s *service, person, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	r := routesapi.Request{Method: method, Path: path, Principal: person, Body: []byte(body)}
	if body != "" {
		r.Headers = map[string][]string{"Content-Type": {"application/json; charset=utf-8"}}
	}

	req, err := r.HTTP(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	w := httptest.NewRecorder()
	s.routes().ServeHTTP(w, req)

	return w
}

func TestSetupShowsOnlyObservedPrinters(t *testing.T) {
	s, _ := testService(t)

	w := call(t, s, "ann", http.MethodGet, "/setup", "")

	var got setup
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", w.Code, w.Body)
	}

	if len(got.Printers) != 1 || got.Printers[0].DeviceID != "a1" {
		t.Fatalf("printers %+v, want only a1", got.Printers)
	}

	if len(got.Controllers) != 2 || got.Controllers[0] != 1 || got.Controllers[1] != 2 {
		t.Fatalf("controllers %v", got.Controllers)
	}

	if strings.Contains(w.Body.String(), "example") {
		t.Fatalf("a controller address leaked: %s", w.Body)
	}
}

func TestPrintersListIsFiltered(t *testing.T) {
	s, _ := testService(t)

	w := call(t, s, "ann", http.MethodGet, "/printers", "")
	if strings.Contains(w.Body.String(), `"b2"`) || !strings.Contains(w.Body.String(), `"a1"`) {
		t.Fatalf("body %s", w.Body)
	}

	w = call(t, s, "", http.MethodGet, "/printers", "")
	if w.Body.String() != "[]\n" {
		t.Fatalf("no person sees %s", w.Body)
	}
}

func TestPutKeepsOtherPeoplesPrinters(t *testing.T) {
	s, _ := testService(t)

	w := call(t, s, "ann", http.MethodPut, "/printers",
		`{"printers":[{"device_id":"a1","controller":1,"leds":59,"first":0,"gap":0,"reverse":true}]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", w.Code, w.Body)
	}

	all := s.store.Printers()
	if len(all) != 2 {
		t.Fatalf("store %+v, want a1 changed and b2 kept", all)
	}

	for _, pr := range all {
		if pr.DeviceID == "a1" && (pr.LEDs != 59 || !pr.Reverse) {
			t.Errorf("a1 not changed: %+v", pr)
		}

		if pr.DeviceID == "b2" && pr.LEDs != 5 {
			t.Errorf("b2 changed: %+v", pr)
		}
	}
}

func TestPutRefusals(t *testing.T) {
	cases := map[string]struct {
		body string
		want int
	}{
		"other printer":   {`{"printers":[{"device_id":"b2","controller":2,"leds":5}]}`, http.StatusForbidden},
		"unknown field":   {`{"printers":[],"extra":1}`, http.StatusBadRequest},
		"not json":        {`printers`, http.StatusBadRequest},
		"no controller 7": {`{"printers":[{"device_id":"a1","controller":7,"leds":5}]}`, http.StatusUnprocessableEntity},
		"too few LEDs":    {`{"printers":[{"device_id":"a1","controller":1,"leds":3}]}`, http.StatusUnprocessableEntity},
	}

	for name, tc := range cases {
		s, _ := testService(t)

		w := call(t, s, "ann", http.MethodPut, "/printers", tc.body)
		if w.Code != tc.want {
			t.Errorf("%s: status %d, want %d (%s)", name, w.Code, tc.want, w.Body)
		}

		if len(s.store.Printers()) != 2 || s.store.Printers()[0].LEDs != 10 {
			t.Errorf("%s: the store changed: %+v", name, s.store.Printers())
		}
	}

	big := `{"printers":[` + strings.Repeat(`{"device_id":"a1","controller":1,"leds":10},`, 2000) + `{}]}`
	s, _ := testService(t)

	if w := call(t, s, "ann", http.MethodPut, "/printers", big); w.Code != http.StatusBadRequest {
		t.Errorf("oversized body: status %d", w.Code)
	}
}

func TestTestRoute(t *testing.T) {
	s, out := testService(t)
	now := time.Now()
	s.painter.now = func() time.Time { return now }

	w := call(t, s, "ann", http.MethodPost, "/test", `{"device_id":"a1","slot":3}`)
	if w.Code != http.StatusNoContent {
		t.Fatalf("status %d, body %s", w.Code, w.Body)
	}

	if !strings.Contains(out.last(endpointA), `4,6,[255,0,0,0]`) {
		t.Fatalf("slot 3 not lit: %s", out.last(endpointA))
	}

	if w = call(t, s, "ann", http.MethodPost, "/test", `{"device_id":"b2","slot":1}`); w.Code != http.StatusForbidden {
		t.Errorf("another person's printer: status %d", w.Code)
	}

	out.mu.Lock()
	out.fail = true
	out.mu.Unlock()

	if w = call(t, s, "ann", http.MethodPost, "/test", `{"device_id":"a1","slot":1}`); w.Code != http.StatusBadGateway {
		t.Errorf("unreachable controller: status %d", w.Code)
	}

	if strings.Contains(w.Body.String(), "example") {
		t.Errorf("the controller address leaked: %s", w.Body)
	}
}

// A slot the strip does not have is an input error (422), not a controller
// failure (502), and nothing is sent for it. Values from the lab run SG-R1.
func TestTestRouteRefusesASlotTheStripDoesNotHave(t *testing.T) {
	s, out := testService(t)

	before := out.count(endpointA)

	for _, slot := range []string{
		"0", "-1", "6", "2147483648", "4611686018427387904", "9223372036854775807", "-4611686018427387904",
	} {
		w := call(t, s, "ann", http.MethodPost, "/test", `{"device_id":"a1","slot":`+slot+`}`)
		if w.Code != http.StatusUnprocessableEntity {
			t.Errorf("slot %s: status %d, body %s, want 422", slot, w.Code, w.Body)
		}
	}

	// Too large for an int: the body does not parse.
	w := call(t, s, "ann", http.MethodPost, "/test", `{"device_id":"a1","slot":9223372036854775808}`)
	if w.Code != http.StatusBadRequest {
		t.Errorf("slot 2^63: status %d, want 400", w.Code)
	}

	if n := out.count(endpointA); n != before {
		t.Errorf("%d bodies sent for slots the strip does not have", n-before)
	}
}

func TestAccessFailsClosed(t *testing.T) {
	s, _ := testService(t)
	s.access = &fakeAccess{fail: true}

	w := call(t, s, "ann", http.MethodGet, "/setup", "")
	if strings.Contains(w.Body.String(), `"a1"`) {
		t.Fatalf("a failing access check showed a printer: %s", w.Body)
	}
}

func TestLateServiceBeforeConfigure(t *testing.T) {
	l := &lateService{}
	w := httptest.NewRecorder()
	l.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/setup", nil))

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d", w.Code)
	}
}

func TestPutOnePrinter(t *testing.T) {
	s, _ := testService(t)

	w := call(t, s, "ann", http.MethodPut, "/printers/a1", `{"controller":1,"leds":59,"first":0,"gap":1,"reverse":true}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", w.Code, w.Body)
	}

	all := s.store.Printers()
	if len(all) != 2 {
		t.Fatalf("store %+v", all)
	}

	for _, pr := range all {
		if pr.DeviceID == "a1" && (pr.LEDs != 59 || pr.Gap != 1 || !pr.Reverse) {
			t.Errorf("a1 not changed: %+v", pr)
		}

		if pr.DeviceID == "b2" && pr.LEDs != 5 {
			t.Errorf("b2 changed: %+v", pr)
		}
	}

	cases := map[string]struct {
		path, body string
		want       int
	}{
		"other printer":      {"/printers/b2", `{"controller":2,"leds":9}`, http.StatusForbidden},
		"body names another": {"/printers/a1", `{"device_id":"b2","controller":1,"leds":9}`, http.StatusBadRequest},
		"invalid layout":     {"/printers/a1", `{"controller":1,"leds":2}`, http.StatusUnprocessableEntity},
		"unknown controller": {"/printers/a1", `{"controller":5,"leds":9}`, http.StatusUnprocessableEntity},
	}

	for name, tc := range cases {
		if w := call(t, s, "ann", http.MethodPut, tc.path, tc.body); w.Code != tc.want {
			t.Errorf("%s: status %d, want %d (%s)", name, w.Code, tc.want, w.Body)
		}
	}
}

func TestDeleteOnePrinter(t *testing.T) {
	s, _ := testService(t)

	if w := call(t, s, "ann", http.MethodDelete, "/printers/b2", ""); w.Code != http.StatusForbidden {
		t.Fatalf("deleting another person's printer: status %d", w.Code)
	}

	if w := call(t, s, "ann", http.MethodDelete, "/printers/a1", ""); w.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", w.Code, w.Body)
	}

	all := s.store.Printers()
	if len(all) != 1 || all[0].DeviceID != "b2" {
		t.Fatalf("store %+v, want only b2", all)
	}
}

func TestOrphansCanBeRemoved(t *testing.T) {
	s, _ := testService(t)

	// b2 is removed from Prusa Connect. Ann never saw it and still cannot.
	s.devices = knownDevices{"a1": true}

	var got setup
	w := call(t, s, "ann", http.MethodGet, "/setup", "")
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got.Orphans != 1 || len(got.Printers) != 1 {
		t.Fatalf("setup %s", w.Body)
	}

	if strings.Contains(w.Body.String(), `"b2"`) {
		t.Fatalf("the removed printer is named: %s", w.Body)
	}

	if w = call(t, s, "ann", http.MethodDelete, "/orphans", ""); w.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", w.Code, w.Body)
	}

	if all := s.store.Printers(); len(all) != 1 || all[0].DeviceID != "a1" {
		t.Fatalf("store %+v, want only a1", all)
	}
}

func TestOrphansNeedAPerson(t *testing.T) {
	s, _ := testService(t)

	// b2 is removed, so a request that may delete orphans would drop it.
	s.devices = knownDevices{"a1": true}

	for _, person := range []string{"", "  "} {
		if w := call(t, s, person, http.MethodDelete, "/orphans", ""); w.Code != http.StatusForbidden {
			t.Fatalf("principal %q: status %d, body %s", person, w.Code, w.Body)
		}
	}

	if len(s.store.Printers()) != 2 {
		t.Fatalf("strips were removed without a person: %+v", s.store.Printers())
	}
}

func TestOrphansKeepPrintersThatExist(t *testing.T) {
	s, _ := testService(t)

	// b2 exists but Ann may not see it: it is no orphan.
	if w := call(t, s, "ann", http.MethodDelete, "/orphans", ""); w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}

	if len(s.store.Printers()) != 2 {
		t.Fatalf("a strip of an existing printer was removed: %+v", s.store.Printers())
	}
}

func TestOnlyJSONIsTaken(t *testing.T) {
	s, out := testService(t)
	before := out.count(endpointA)

	for _, kind := range []string{"", "text/plain", "application/x-www-form-urlencoded", "multipart/form-data; boundary=x"} {
		for _, route := range []struct{ method, path, body string }{
			{http.MethodPost, "/test", `{"device_id":"a1","slot":1}`},
			{http.MethodPut, "/printers/a1", `{"controller":1,"leds":9}`},
			{http.MethodPut, "/printers", `{"printers":[]}`},
		} {
			r := routesapi.Request{Method: route.method, Path: route.path, Principal: "ann", Body: []byte(route.body)}
			if kind != "" {
				r.Headers = map[string][]string{"Content-Type": {kind}}
			}

			req, err := r.HTTP(t.Context())
			if err != nil {
				t.Fatal(err)
			}

			w := httptest.NewRecorder()
			s.routes().ServeHTTP(w, req)

			if w.Code != http.StatusUnsupportedMediaType {
				t.Errorf("%s %s as %q: status %d, want 415", route.method, route.path, kind, w.Code)
			}
		}
	}

	if n := out.count(endpointA) - before; n != 0 {
		t.Fatalf("a refused request lit the strip (%d sends)", n)
	}

	if s.store.Printers()[0].LEDs != 10 {
		t.Fatalf("a refused request changed the store: %+v", s.store.Printers())
	}
}
