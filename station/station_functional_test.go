//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package station_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/backend"
	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/mqtt"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/station"
)

// The station tests replace EVerest with two hand-written fakes: a Runtime
// that records its calls and a Bus that answers like the EVerest API
// modules (docs/testing.md section 1).

const (
	stationID   = "cp001"
	maxCurrentA = 32
	twoEVSEs    = 2
	evse1       = 1
	evse2       = 2
	noSuchEVSE  = 3
	one         = 1
	two         = 2
	first       = 0
	notDC       = 0
	waitLimit   = 5 * time.Second
	shortWait   = 50 * time.Millisecond
	cardUID     = "AABBCCDD"
	heartbeatT  = "everest_api/1/+/+/e2m/heartbeat"
	eventsT     = "everest_api/1/evse_manager_consumer/+/e2m/session_event"
	tokenT      = "everest_api/1/auth_token_provider/token_api/m2e/" +
		"provided_token"
	stationName = "vevse-" + stationID
	moduleLevel = 3
	evseModule1 = "evse_api_1"
	managerFile = "config.yaml"

	// The names of the calls that the tests make more than once.
	demandCall = "demand"
	pauseCall  = "pause"
	resumeCall = "resume"
	faultCall  = "fault"
)

// eventStamp is the time stamp of the session events the tests send.
const eventStamp = "2026-12-21T12:00:00Z"

// halfDemand is a single-phase car at half the EVSE current.
func halfDemand() carsim.Demand {
	return carsim.Demand{
		CurrentA: maxCurrentA / twoEVSEs,
		Phases:   carsim.SinglePhase,
	}
}

// fullDemand is the demand of the test config.
func fullDemand() carsim.Demand {
	return carsim.Demand{CurrentA: maxCurrentA, Phases: carsim.ThreePhases}
}

func newRuntime(startErr error) *fakeRuntime {
	return &fakeRuntime{
		mu: sync.Mutex{}, started: nil, stopped: nil, startErr: startErr,
		onStop: nil,
	}
}

var errFake = errors.New("fake")

// fakeRuntime records Start and Stop.
type fakeRuntime struct {
	mu       sync.Mutex
	started  []backend.Station
	stopped  []string
	startErr error
	onStop   func() // what EVerest does while it stops, or nil
}

func (r *fakeRuntime) Start(_ context.Context, vevse backend.Station) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.started = append(r.started, vevse)

	return r.startErr
}

func (r *fakeRuntime) Stop(_ context.Context, name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.stopped = append(r.stopped, name)

	if r.onStop != nil {
		r.onStop()
	}

	return nil
}

func (r *fakeRuntime) stops() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]string(nil), r.stopped...)
}

// fakeBus answers the heartbeat subscription with a heartbeat of every
// module in ready, and keeps every subscription so a test can push
// messages.
type fakeBus struct {
	ready     []string
	noEnabled bool
	disabled  bool

	mu        sync.Mutex
	subs      map[string]chan mqtt.Message
	published []mqtt.Message
	refuses   error // of Publish, or nil
	closed    bool
}

func newFakeBus(ready ...string) *fakeBus {
	return &fakeBus{
		ready:     ready,
		noEnabled: false,
		disabled:  false,
		mu:        sync.Mutex{},
		subs:      map[string]chan mqtt.Message{},
		published: nil,
		refuses:   nil,
		closed:    false,
	}
}

func (b *fakeBus) Publish(topic string, payload []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.refuses != nil {
		return b.refuses
	}

	b.published = append(b.published,
		mqtt.Message{Topic: topic, Payload: payload})

	return nil
}

func (b *fakeBus) Subscribe(
	_ context.Context,
	filter string,
) (<-chan mqtt.Message, error) {
	out := make(chan mqtt.Message, len(b.ready)+one)

	for _, msg := range b.answer(filter) {
		out <- msg
	}

	b.mu.Lock()
	b.subs[filter] = out
	b.mu.Unlock()

	return out, nil
}

func (b *fakeBus) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if !b.closed {
		b.closed = true

		for _, out := range b.subs {
			close(out)
		}
	}

	return nil
}

// answer returns what EVerest sends at once on a new subscription: the
// heartbeats of the ready modules, and Enabled for every ready EVSE.
func (b *fakeBus) answer(filter string) []mqtt.Message {
	var msgs []mqtt.Message

	for _, topic := range b.ready {
		module := strings.Split(topic, "/")[moduleLevel]

		switch {
		case filter == heartbeatT:
			msgs = append(
				msgs,
				mqtt.Message{Topic: topic, Payload: []byte("1")},
			)
		case filter == eventsT && !b.noEnabled &&
			strings.HasPrefix(module, "evse_api_"):
			msgs = append(msgs, enabledEvent(module, b.bootEvent()))
		default:
		}
	}

	return msgs
}

// bootEvent is what every ready EVSE reports at boot.
func (b *fakeBus) bootEvent() station.EventName {
	if b.disabled {
		return station.Disabled
	}

	return station.Enabled
}

func (b *fakeBus) push(t *testing.T, filter string, msg mqtt.Message) {
	t.Helper()

	b.channel(filter) <- msg
}

// channel returns the subscription of filter.
func (b *fakeBus) channel(filter string) chan<- mqtt.Message {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.subs[filter]
}

func (b *fakeBus) messages() []mqtt.Message {
	b.mu.Lock()
	defer b.mu.Unlock()

	return append([]mqtt.Message(nil), b.published...)
}

// enabledEvent is the Enabled session event of an evse_api_N module.
func enabledEvent(module string, name station.EventName) mqtt.Message {
	return mqtt.Message{
		Topic: mqtt.APITopic(mqtt.EvseManagerConsumerAPI, module,
			mqtt.EverestToModule, "session_event"),
		Payload: []byte(`{"uuid":"","event":"` + string(name) +
			`","timestamp":""}`),
	}
}

func heartbeatOf(api, module string) string {
	return mqtt.APITopic(api, module, mqtt.EverestToModule, "heartbeat")
}

// readyModules are the heartbeats of a station with two EVSEs.
func readyModules() []string {
	return []string{
		heartbeatOf(mqtt.AuthTokenProviderAPI, "token_api"),
		heartbeatOf(mqtt.EvseManagerConsumerAPI, evseModule1),
		heartbeatOf(mqtt.EvseManagerConsumerAPI, "evse_api_2"),
	}
}

func testProfile() profile.Profile {
	return profile.Profile{
		OCPPVersion:       profile.OCPP16,
		StationID:         stationID,
		CSMSURL:           "ws://localhost:8180/",
		SecurityProfile:   profile.SecurityProfileNone,
		BasicAuthPassword: "",
		EVSEs:             twoEVSEs,
		ConnectorType:     "cType2",
		MaxCurrentA:       maxCurrentA,
		Phases:            profile.ThreePhases,
		DCPowerW:          notDC,
		DCVoltageV:        notDC,
		Vendor:            "evcore",
		Model:             "virtual-evse",
		FirmwareVersion:   "0.1",
		MeterInterval:     time.Minute,
		CSMSRootCA:        "",
		Certificate:       "",
		CertificateKey:    "",
		OrganizationName:  "",
		CountryName:       "",
	}
}

func testConfig(
	t *testing.T,
	runtime backend.Runtime,
	bus station.Bus,
) station.Config {
	t.Helper()

	return station.Config{
		Profile: testProfile(),
		Dir:     filepath.Join(t.TempDir(), stationID),
		// The folder EVerest sees is a slash path on every host OS.
		EVerestDir: "/var/lib/vevse/" + stationID,
		Runtime:    runtime,
		Dial: func(context.Context) (station.Bus, error) {
			return bus, nil
		},
		Demand: fullDemand(),
		Relay:  false,
	}
}

// started returns a running station with a fake runtime and bus.
func started(t *testing.T) (*station.Station, *fakeRuntime, *fakeBus) {
	t.Helper()

	runtime := newRuntime(nil)
	bus := newFakeBus(readyModules()...)

	vevse, err := station.New(testConfig(t, runtime, bus))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()

	err = vevse.Start(ctx)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = vevse.Stop(context.Background()) // already stopped is fine
	})

	return vevse, runtime, bus
}

// The caller can tell a call that it gave up from a broker that is late.
func TestStart_cancelledWithoutBroker(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	cfg := testConfig(t, newRuntime(nil), nil)
	cfg.Dial = func(context.Context) (station.Bus, error) {
		cancel()

		return nil, errFake
	}

	vevse, err := station.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.Start(ctx)
	for _, want := range []error{
		station.ErrNotReady, context.Canceled, errFake,
	} {
		if !errors.Is(err, want) {
			t.Errorf("got %v, want %v", err, want)
		}
	}
}

func TestNew_invalidConfig(t *testing.T) {
	t.Parallel()

	runtime := newRuntime(nil)
	bus := newFakeBus()
	cases := map[string]func(*station.Config){
		"profile":     func(c *station.Config) { c.Profile.EVSEs = first },
		demandCall:    func(c *station.Config) { c.Demand.CurrentA = first },
		"dir":         func(c *station.Config) { c.Dir = "cp001" },
		"everest dir": func(c *station.Config) { c.EVerestDir = "etc" },
		"runtime":     func(c *station.Config) { c.Runtime = nil },
		"dial":        func(c *station.Config) { c.Dial = nil },
	}

	for name, change := range cases {
		cfg := testConfig(t, runtime, bus)
		change(&cfg)

		_, err := station.New(cfg)
		if !errors.Is(err, station.ErrInvalidConfig) {
			t.Errorf("%s: got %v, want ErrInvalidConfig", name, err)
		}
	}
}

func TestStart_writesFilesAndRuns(t *testing.T) {
	t.Parallel()

	vevse, runtime, _ := started(t)

	if len(runtime.started) != one {
		t.Fatalf("runtime started %d times, want 1", len(runtime.started))
	}

	got := runtime.started[first]
	if got.Name != stationName {
		t.Errorf("name %q", got.Name)
	}

	manager, err := os.ReadFile(filepath.Join(got.ConfigDir, managerFile))
	if err != nil {
		t.Fatal(err)
	}

	want := `UserConfigPath: "/var/lib/vevse/` + stationID + `/ocpp16.json"`
	if !strings.Contains(string(manager), want) {
		t.Errorf("config.yaml lacks %s", want)
	}

	if !errors.Is(vevse.Start(t.Context()), station.ErrRunning) {
		t.Error("second Start: want ErrRunning")
	}
}

func TestStart_everestDir(t *testing.T) {
	t.Parallel()

	for _, inside := range everestDirs() {
		runtime := newRuntime(nil)
		cfg := testConfig(t, runtime, newFakeBus(readyModules()...))
		cfg.EVerestDir = inside

		want := inside + "/ocpp16.json"
		if inside == "" { // EVerest sees the folder of this host
			want = path.Join(cfg.Dir, "ocpp16.json")
		}

		manager := managerOf(t, cfg)
		if !strings.Contains(manager, strconv.Quote(want)) {
			t.Errorf("EVerestDir %q: config.yaml lacks %s", inside, want)
		}

		if got := runtime.started[first].ConfigDir; got != cfg.Dir {
			t.Errorf("runtime got %q, want the host folder", got)
		}
	}
}

// everestDirs returns the values of EVerestDir to test. Without one, EVerest
// gets the folder of this host, which on Windows has no slashes.
func everestDirs() []string {
	if goruntime.GOOS == "windows" {
		return []string{"/etc/vevse"}
	}

	return []string{"/etc/vevse", ""}
}

// managerOf starts and stops a station, and returns its config.yaml.
func managerOf(t *testing.T, cfg station.Config) string {
	t.Helper()

	vevse, err := station.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	err = errors.Join(vevse.Start(t.Context()), vevse.Stop(t.Context()))
	if err != nil {
		t.Fatal(err)
	}

	manager, err := os.ReadFile(filepath.Join(cfg.Dir, managerFile))
	if err != nil {
		t.Fatal(err)
	}

	return string(manager)
}

// EVerest must not find the device model of an earlier start with another
// OCPP version.
func TestStart_removesOldFiles(t *testing.T) {
	t.Parallel()

	cfg := testConfig(t, newRuntime(nil), nil)
	cfg.Dial = func(context.Context) (station.Bus, error) {
		return newFakeBus(readyModules()...), nil
	}

	for version, want := range map[profile.Version]string{
		profile.OCPP21: "device-model.json",
		profile.OCPP16: "ocpp16.json",
	} {
		for _, next := range []profile.Version{
			profile.OCPP16, profile.OCPP201, version,
		} {
			cfg.Profile.OCPPVersion = next
			_ = managerOf(t, cfg)
		}

		got, err := filepath.Glob(filepath.Join(cfg.Dir, "*.*"))
		if err != nil {
			t.Fatal(err)
		}

		wantPaths := []string{
			filepath.Join(cfg.Dir, managerFile), filepath.Join(cfg.Dir, want),
		}
		if !slices.Equal(got, wantPaths) {
			t.Errorf("%s: got %q, want %q", version, got, wantPaths)
		}
	}
}

func TestStart_notReady(t *testing.T) {
	t.Parallel()

	runtime := newRuntime(nil)
	// evse_api_2 never reports ready.
	bus := newFakeBus(readyModules()[:two]...)

	vevse, err := station.New(testConfig(t, runtime, bus))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), shortWait)
	defer cancel()

	err = vevse.Start(ctx)
	if !errors.Is(err, station.ErrNotReady) {
		t.Fatalf("got %v, want ErrNotReady", err)
	}

	if len(runtime.stops()) != one {
		t.Error("a failed start must stop EVerest")
	}
}

// The heartbeats come before the simulated car is ready; Start must also
// wait for Enabled.
func TestStart_waitsForEnabled(t *testing.T) {
	t.Parallel()

	bus := newFakeBus(readyModules()...)
	bus.noEnabled = true

	vevse, err := station.New(testConfig(t, newRuntime(nil), bus))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), shortWait)
	defer cancel()

	err = vevse.Start(ctx)
	if !errors.Is(err, station.ErrNotReady) {
		t.Fatalf("got %v, want ErrNotReady", err)
	}
}

// An EVSE made Inoperative stays so across a restart (OCPP 1.6 section
// 5.2); EVerest then reports Disabled at boot, and the station is ready.
func TestStart_disabledIsReady(t *testing.T) {
	t.Parallel()

	bus := newFakeBus(readyModules()...)
	bus.disabled = true

	vevse, err := station.New(testConfig(t, newRuntime(nil), bus))
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	_ = vevse.Stop(t.Context())
}

// While EVerest boots, the other methods answer at once.
func TestStart_otherCallsDoNotWait(t *testing.T) {
	t.Parallel()

	bus := newFakeBus(readyModules()...)
	cfg := testConfig(t, newRuntime(nil), bus)
	dialing := make(chan struct{})
	release := make(chan struct{})
	cfg.Dial = func(context.Context) (station.Bus, error) {
		close(dialing)
		<-release

		return bus, nil
	}

	vevse, err := station.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	started := make(chan error, one)

	go func() { started <- vevse.Start(t.Context()) }()

	// A Start that fails before it dials must fail the test, not hang it.
	select {
	case <-dialing:
	case err := <-started:
		t.Fatalf("Start ended before it dialed: %v", err)
	}

	if !errors.Is(vevse.PlugIn(evse1), station.ErrNotRunning) {
		t.Error("PlugIn while starting: want ErrNotRunning")
	}

	if !errors.Is(vevse.Start(t.Context()), station.ErrRunning) {
		t.Error("Start while starting: want ErrRunning")
	}

	close(release)

	err = <-started
	if err != nil {
		t.Fatal(err)
	}

	_ = vevse.Stop(t.Context())
}

func TestStart_runtimeFails(t *testing.T) {
	t.Parallel()

	runtime := newRuntime(errFake)

	vevse, err := station.New(testConfig(t, runtime, newFakeBus()))
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.Start(t.Context())
	if !errors.Is(err, errFake) {
		t.Fatalf("got %v, want the runtime error", err)
	}
}

func TestStart_dialRetries(t *testing.T) {
	t.Parallel()

	runtime := newRuntime(nil)
	bus := newFakeBus(readyModules()...)
	cfg := testConfig(t, runtime, bus)
	attempts := first
	cfg.Dial = func(context.Context) (station.Bus, error) {
		attempts++
		if attempts == one {
			return nil, errFake
		}

		return bus, nil
	}

	vevse, err := station.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	_ = vevse.Stop(t.Context())

	if attempts != two {
		t.Errorf("dialled %d times, want 2", attempts)
	}
}

func TestStop(t *testing.T) {
	t.Parallel()

	vevse, runtime, _ := started(t)

	err := vevse.Stop(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	got := runtime.stops()
	if len(got) != one || got[first] != stationName {
		t.Errorf("stopped %v", got)
	}

	if !errors.Is(vevse.Stop(t.Context()), station.ErrNotRunning) {
		t.Error("second Stop: want ErrNotRunning")
	}

	if !errors.Is(vevse.PlugIn(evse1), station.ErrNotRunning) {
		t.Error("PlugIn after Stop: want ErrNotRunning")
	}
}

// carStep is one car command: the station call and the carsim command it
// must publish.
type carStep struct {
	name string
	run  func() error
	want func() (carsim.Command, error)
}

func carSteps(vevse *station.Station) []carStep {
	half := halfDemand()

	return []carStep{
		{
			"plug in", func() error { return vevse.PlugIn(evse1) },
			func() (carsim.Command, error) {
				return carsim.PlugIn(evse1, fullDemand())
			},
		},
		{
			"plug in at 2", func() error { return vevse.PlugIn(evse2) },
			func() (carsim.Command, error) {
				return carsim.PlugIn(evse2, fullDemand())
			},
		},
		{
			"set demand", func() error { return vevse.SetDemand(evse2, half) },
			func() (carsim.Command, error) {
				return carsim.SetDemand(evse2, half)
			},
		},
		{
			pauseCall, func() error { return vevse.Pause(evse2) },
			func() (carsim.Command, error) {
				return carsim.Pause(evse2), nil
			},
		},
		{
			resumeCall, func() error { return vevse.Resume(evse2) },
			func() (carsim.Command, error) {
				return carsim.SetDemand(evse2, half)
			},
		},
		{
			faultCall, func() error { return vevse.CarFault(evse1) },
			func() (carsim.Command, error) {
				return carsim.Fault(evse1), nil
			},
		},
		{
			"unplug", func() error { return vevse.Unplug(evse1) },
			func() (carsim.Command, error) {
				return carsim.Unplug(evse1), nil
			},
		},
	}
}

func TestCarCommands(t *testing.T) {
	t.Parallel()

	vevse, _, bus := started(t)

	for index, step := range carSteps(vevse) {
		want := runStep(t, step)

		got := bus.messages()[index]
		if got.Topic != want.Topic || string(got.Payload) != want.Payload {
			t.Errorf("%s: got %s %q, want %s %q", step.name,
				got.Topic, got.Payload, want.Topic, want.Payload)
		}
	}
}

// The simulated car takes every command for a car that is there, so nothing
// is sent without one.
func TestCarCommands_withoutACar(t *testing.T) {
	t.Parallel()

	vevse, _, bus := started(t)

	err := errors.Join(
		vevse.Pause(evse1), vevse.Resume(evse1), vevse.CarFault(evse1),
	)
	if err != nil {
		t.Error(err)
	}

	if got := bus.messages(); len(got) != first {
		t.Errorf("sent %q, want nothing", got)
	}
}

func TestCarCommands_stopped(t *testing.T) {
	t.Parallel()

	bus := newFakeBus(readyModules()...)

	vevse, err := station.New(testConfig(t, newRuntime(nil), bus))
	if err != nil {
		t.Fatal(err)
	}

	for name, call := range map[string]func() error{
		demandCall: func() error {
			return vevse.SetDemand(evse1, halfDemand())
		},
		pauseCall:  func() error { return vevse.Pause(evse1) },
		resumeCall: func() error { return vevse.Resume(evse1) },
		faultCall:  func() error { return vevse.CarFault(evse1) },
	} {
		if !errors.Is(call(), station.ErrNotRunning) {
			t.Errorf("%s: want ErrNotRunning", name)
		}
	}

	// A refused demand changes nothing for the next car.
	err = errors.Join(vevse.Start(t.Context()), vevse.PlugIn(evse1),
		vevse.Stop(t.Context()))
	if err != nil {
		t.Fatal(err)
	}

	want, err := carsim.PlugIn(evse1, fullDemand())
	if err != nil {
		t.Fatal(err)
	}

	if got := string(bus.messages()[first].Payload); got != want.Payload {
		t.Errorf("plug in sent %q, want %q", got, want.Payload)
	}
}

// Without a car the demand waits for the next one, also after a reboot.
func TestSetDemand_beforeTheCar(t *testing.T) {
	t.Parallel()

	vevse, _, bus := started(t)

	err := errors.Join(
		vevse.PlugIn(evse1),
		vevse.Unplug(evse1),
		vevse.SetDemand(evse1, halfDemand()),
		vevse.PlugIn(evse1),
		vevse.Reboot(t.Context()),
		vevse.SetDemand(evse1, fullDemand()),
	)
	if err != nil {
		t.Fatal(err)
	}

	want, err := carsim.PlugIn(evse1, halfDemand())
	if err != nil {
		t.Fatal(err)
	}

	const sent = 3 // plug in, unplug, plug in

	got := bus.messages()
	if len(got) != sent || string(got[sent-one].Payload) != want.Payload {
		t.Errorf("sent %q, want %d messages with %q last", got, sent,
			want.Payload)
	}
}

// A car that can use three phases draws from one at a charger with one phase.
func TestCarCommands_onePhase(t *testing.T) {
	t.Parallel()

	bus := newFakeBus(readyModules()...)
	cfg := testConfig(t, newRuntime(nil), bus)
	cfg.Profile.Phases = profile.SinglePhase

	vevse, err := station.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = vevse.Stop(context.Background()) // a failed start is fine
	})

	one := carsim.Demand{CurrentA: maxCurrentA, Phases: carsim.SinglePhase}

	plugIn, plugInErr := carsim.PlugIn(evse1, one)
	set, setErr := carsim.SetDemand(evse1, one)

	err = errors.Join(plugInErr, setErr, vevse.Start(t.Context()),
		vevse.PlugIn(evse1), vevse.SetDemand(evse1, fullDemand()))
	if err != nil {
		t.Fatal(err)
	}

	got := bus.messages()
	if string(got[first].Payload) != plugIn.Payload ||
		string(got[evse1].Payload) != set.Payload {
		t.Errorf("sent %q, want %q and %q", got, plugIn.Payload, set.Payload)
	}
}

// At a DC charger the car talks to the charger, and asks for all the power.
func TestCarCommands_dc(t *testing.T) {
	t.Parallel()

	const watt, volt = 50_000, 500

	bus := newFakeBus(readyModules()...)
	runtime := newRuntime(nil)
	cfg := testConfig(t, runtime, bus)
	cfg.Profile.DCPowerW, cfg.Profile.DCVoltageV = watt, volt

	vevse, err := station.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = vevse.Stop(context.Background()) // a failed start is fine
	})

	err = errors.Join(vevse.Start(t.Context()), vevse.PlugIn(evse1),
		vevse.Pause(evse1), vevse.Resume(evse1), vevse.Unplug(evse1))
	if err != nil {
		t.Fatal(err)
	}

	got := bus.messages()
	for index, want := range []carsim.Command{
		carsim.PlugInDC(evse1), carsim.PauseDC(evse1),
		carsim.ResumeDC(evse1), carsim.UnplugDC(evse1),
	} {
		if string(got[index].Payload) != want.Payload {
			t.Errorf("got %q, want %q", got[index].Payload, want.Payload)
		}
	}

	if !errors.Is(vevse.SetDemand(evse1, halfDemand()), station.ErrDCDemand) {
		t.Error("SetDemand: want ErrDCDemand")
	}
}

// The station remembers the car as its last command left it, also when two
// callers move the car at the same time.
// A demand that the car did not get is not for the next car either.
func TestSetDemand_fails(t *testing.T) {
	t.Parallel()

	vevse, _, bus := started(t)

	err := vevse.PlugIn(evse1)
	if err != nil {
		t.Fatal(err)
	}

	bus.refuses = errFake

	err = vevse.SetDemand(evse1, halfDemand())
	if !errors.Is(err, errFake) {
		t.Fatalf("got %v, want errFake", err)
	}

	bus.refuses = nil

	err = vevse.PlugIn(evse1)
	if err != nil {
		t.Fatal(err)
	}

	sent := bus.messages()
	if got := sent[one]; string(got.Payload) != string(sent[first].Payload) {
		t.Errorf("the next car got %s, want %s", got.Payload,
			sent[first].Payload)
	}
}

func TestSetDemand_afterConcurrentMoves(t *testing.T) {
	t.Parallel()

	const rounds = 200

	vevse, _, bus := started(t)

	for range rounds {
		err := moveTwice(vevse)
		if err != nil {
			t.Fatal(err)
		}

		before := bus.messages()
		hasCar := string(before[len(before)-one].Payload) !=
			carsim.Unplug(evse1).Payload

		err = vevse.SetDemand(evse1, halfDemand())
		isSent := len(bus.messages()) > len(before)

		if err != nil || isSent != hasCar {
			t.Fatalf("a car is there: %t, demand sent: %t, %v", hasCar,
				isSent, err)
		}
	}
}

// moveTwice plugs a car in and out at the same time.
func moveTwice(vevse *station.Station) error {
	plugged := make(chan error)

	go func() { plugged <- vevse.PlugIn(evse1) }()

	return errors.Join(vevse.Unplug(evse1), <-plugged)
}

// runStep runs the station call and returns the command it must publish.
func runStep(t *testing.T, step carStep) carsim.Command {
	t.Helper()

	err := step.run()
	if err != nil {
		t.Fatalf("%s: %v", step.name, err)
	}

	want, err := step.want()
	if err != nil {
		t.Fatal(err)
	}

	return want
}

func mustTime(t *testing.T, stamp string) time.Time {
	t.Helper()

	parsed, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		t.Fatal(err)
	}

	return parsed
}

func TestCarCommands_errors(t *testing.T) {
	t.Parallel()

	vevse, _, _ := started(t)

	calls := map[string]func() error{
		"plug in": func() error { return vevse.PlugIn(noSuchEVSE) },
		"unplug":  func() error { return vevse.Unplug(first) },
		demandCall: func() error {
			return vevse.SetDemand(noSuchEVSE, halfDemand())
		},
		pauseCall:  func() error { return vevse.Pause(noSuchEVSE) },
		resumeCall: func() error { return vevse.Resume(noSuchEVSE) },
		faultCall:  func() error { return vevse.CarFault(noSuchEVSE) },
		"token": func() error {
			return vevse.PresentToken(noSuchEVSE,
				station.Token{Value: cardUID, Type: station.TokenISO14443})
		},
	}

	for name, call := range calls {
		if !errors.Is(call(), station.ErrNoEVSE) {
			t.Errorf("%s: want ErrNoEVSE", name)
		}
	}

	err := vevse.SetDemand(evse1, carsim.Demand{CurrentA: first, Phases: one})
	if !errors.Is(err, carsim.ErrInvalidDemand) {
		t.Errorf("SetDemand: got %v, want ErrInvalidDemand", err)
	}
}

func TestPresentToken(t *testing.T) {
	t.Parallel()

	vevse, _, bus := started(t)

	err := vevse.PresentToken(evse2,
		station.Token{Value: cardUID, Type: station.TokenISO14443})
	if err != nil {
		t.Fatal(err)
	}

	got := bus.messages()[first]
	want := `{"id_token":{"value":"AABBCCDD","type":"ISO14443"},` +
		`"authorization_type":"RFID","connectors":[2]}`

	if got.Topic != tokenT || string(got.Payload) != want {
		t.Errorf("got %s %s, want %s %s", got.Topic, got.Payload, tokenT, want)
	}

	err = vevse.PresentToken(evse1, station.Token{Value: "", Type: ""})
	if !errors.Is(err, station.ErrInvalidToken) {
		t.Errorf("empty token: got %v, want ErrInvalidToken", err)
	}
}

func sessionEvent(t *testing.T, module, name string) mqtt.Message {
	t.Helper()

	payload, err := json.Marshal(map[string]any{
		"uuid":         "session-1",
		"event":        name,
		"timestamp":    eventStamp,
		"connector_id": one,
	})
	if err != nil {
		t.Fatal(err)
	}

	return mqtt.Message{
		Topic: mqtt.APITopic(mqtt.EvseManagerConsumerAPI, module,
			mqtt.EverestToModule, "session_event"),
		Payload: payload,
	}
}

func receive(t *testing.T, events <-chan station.Event) (station.Event, bool) {
	t.Helper()

	select {
	case event, open := <-events:
		return event, open
	case <-time.After(waitLimit):
		t.Fatal("no event")

		var none station.Event

		return none, false
	}
}

func TestEvents(t *testing.T) {
	t.Parallel()

	vevse, _, bus := started(t)

	events, err := vevse.Events(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	// Bad messages are skipped: a topic without an EVSE, a payload that is
	// not a session event.
	bus.push(t, eventsT, sessionEvent(t, "token_api", "Enabled"))
	bus.push(t, eventsT, mqtt.Message{
		Topic: sessionEvent(t, evseModule1, "").Topic, Payload: []byte("{"),
	})
	bus.push(t, eventsT, sessionEvent(t, "evse_api_2", "TransactionStarted"))

	event, _ := receive(t, events)
	want := station.Event{
		EVSE:      evse2,
		Name:      station.TransactionStarted,
		SessionID: "session-1",
		Time:      mustTime(t, eventStamp),
	}

	if event != want {
		t.Errorf("got %+v, want %+v", event, want)
	}
}

func TestEvents_endWithContext(t *testing.T) {
	t.Parallel()

	vevse, _, _ := started(t)

	ctx, cancel := context.WithCancel(t.Context())

	events, err := vevse.Events(ctx)
	if err != nil {
		t.Fatal(err)
	}

	cancel()

	if _, open := receive(t, events); open {
		t.Error("channel still open after ctx ended")
	}
}

func TestEvents_endWithStop(t *testing.T) {
	t.Parallel()

	vevse, _, _ := started(t)

	events, err := vevse.Events(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.Stop(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if _, open := receive(t, events); open {
		t.Error("channel still open after Stop")
	}

	_, err = vevse.Events(t.Context())
	if !errors.Is(err, station.ErrNotRunning) {
		t.Errorf("Events after Stop: got %v, want ErrNotRunning", err)
	}
}

// The broker can go away while the station still counts as running.
func TestEvents_afterTheBrokerIsLost(t *testing.T) {
	t.Parallel()

	vevse, _, bus := started(t)

	before, err := vevse.Events(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	_ = bus.Close()

	expectClosed(t, before) // the loop that passes events on has ended

	after, err := vevse.Events(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if _, open := receive(t, after); open {
		t.Error("channel still open without a broker")
	}
}

// A reader that takes no events holds nobody else up, and its channel closes
// too when the broker is lost.
func TestEvents_slowReader(t *testing.T) {
	t.Parallel()

	vevse, _, bus := started(t)

	slow, err := vevse.Events(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	prompt, err := vevse.Events(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	for range two * two { // more than the bus and the loop can hold
		bus.channel(eventsT) <- sessionEvent(t, evseModule1,
			"TransactionStarted")

		if _, open := receive(t, prompt); !open {
			t.Fatal("the channel closed before the broker was lost")
		}
	}

	_ = bus.Close()

	expectClosed(t, prompt)

	for range slow { // the channel closes, or this never ends
	}
}
