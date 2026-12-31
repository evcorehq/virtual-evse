//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package station_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/backend"
	"github.com/evcorehq/virtual-evse/internal/testutil"
	"github.com/evcorehq/virtual-evse/station"
)

const (
	pollEvery = 5 * time.Millisecond
	twice     = 2
	oneStart  = 1

	folderMode  = 0o700
	ownFileMode = 0o600
)

// exit ends the last EVerest that the runtime started, as a Reset does.
func (r *fakeRuntime) exit() { r.last().OnExit() }

func (r *fakeRuntime) last() backend.Station {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.started[len(r.started)-one]
}

func (r *fakeRuntime) starts() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.started)
}

// await waits until the condition holds.
func await(t *testing.T, what string, holds func() bool) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()

	for !holds() {
		select {
		case <-ctx.Done():
			t.Fatalf("waited too long: %s", what)
		case <-time.After(pollEvery):
		}
	}
}

// endEVerest ends EVerest, and waits until the station runs again.
func endEVerest(t *testing.T, vevse *station.Station, runtime *fakeRuntime) {
	t.Helper()

	events, err := vevse.Events(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	runtime.exit()
	expectClosed(t, events)

	await(t, "the station runs again", func() bool {
		return vevse.PlugIn(evse1) == nil
	})
}

// After a Reset the station boots again: OCPP 1.6 section 5.14, and B11.FR.03
// and B11.FR.04 of OCPP 2.0.1 and 2.1 Part 2.
func TestRestart_whenEVerestEnds(t *testing.T) {
	t.Parallel()

	vevse, runtime, write := rebootable(t)

	messages, err := vevse.Messages(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	endEVerest(t, vevse, runtime)
	endEVerest(t, vevse, runtime)

	starts, stops := runtime.starts(), len(runtime.stops())
	if starts != oneStart+twice || stops != twice {
		t.Errorf("%d starts and %d stops, want 3 and 2", starts, stops)
	}

	write("boot2", heartbeat1)
	expectText(t, messages, heartbeat1)

	err = vevse.Stop(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	expectClosed(t, messages)
}

// heldRuntime holds up every start after the first one until its context ends.
type heldRuntime struct {
	*fakeRuntime

	held chan struct{}
}

func (r *heldRuntime) Start(ctx context.Context, vevse backend.Station) error {
	err := r.fakeRuntime.Start(ctx, vevse)
	if r.starts() == oneStart {
		return err
	}

	r.held <- struct{}{}

	<-ctx.Done()

	return errFake
}

func TestRestart_stopEndsIt(t *testing.T) {
	t.Parallel()

	runtime := &heldRuntime{
		fakeRuntime: newRuntime(nil), held: make(chan struct{}),
	}

	vevse, err := station.New(testConfig(t, runtime,
		newFakeBus(readyModules()...)))
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	runtime.exit()
	<-runtime.held

	if !errors.Is(vevse.Unplug(evse1), station.ErrNotRunning) {
		t.Error("Unplug during the restart: want ErrNotRunning")
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if !errors.Is(vevse.Reboot(ctx), context.Canceled) {
		t.Error("Reboot during the restart: want context.Canceled")
	}

	err = vevse.Stop(t.Context())
	if err != nil {
		t.Errorf("Stop during the restart: %v", err)
	}

	if vevse.HasEnded(t.Context()) {
		t.Error("the station ended by itself, want a stop")
	}

	if !errors.Is(vevse.Stop(t.Context()), station.ErrNotRunning) {
		t.Error("second Stop: want ErrNotRunning")
	}
}

// failingRuntime starts EVerest once only.
type failingRuntime struct{ *fakeRuntime }

func (r *failingRuntime) Start(
	ctx context.Context, vevse backend.Station,
) error {
	err := r.fakeRuntime.Start(ctx, vevse)
	if r.starts() == oneStart {
		return err
	}

	return errFake
}

func TestHasEnded(t *testing.T) {
	t.Parallel()

	runtime := &failingRuntime{fakeRuntime: newRuntime(nil)}

	vevse, err := station.New(testConfig(t, runtime,
		newFakeBus(readyModules()...)))
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if vevse.HasEnded(t.Context()) {
		t.Error("the station ended after its start")
	}

	runtime.exit()
	await(t, "the station has ended", func() bool {
		return vevse.HasEnded(t.Context())
	})

	if !errors.Is(vevse.Stop(t.Context()), station.ErrNotRunning) {
		t.Error("Stop: want ErrNotRunning")
	}
}

// EVerest can end while Stop runs. The station is stopped then too, and no
// restart goes on.
func TestStop_whileEVerestEnds(t *testing.T) {
	t.Parallel()

	const rounds = 300

	vevse, runtime, _ := rebootable(t)

	for range rounds {
		go runtime.last().OnExit()

		err := vevse.Stop(t.Context())
		if err != nil {
			t.Fatalf("Stop: %v", err)
		}

		expectAllStopped(t, runtime)

		err = vevse.Start(t.Context())
		if err != nil {
			t.Fatalf("Start: %v", err)
		}
	}

	err := vevse.Stop(t.Context())
	if err != nil {
		t.Fatal(err)
	}
}

func expectAllStopped(t *testing.T, runtime *fakeRuntime) {
	t.Helper()

	starts, stops := runtime.starts(), len(runtime.stops())
	if starts != stops {
		t.Fatalf("%d starts and %d stops", starts, stops)
	}
}

// A CSMS can send a Reset as soon as it accepts the station, which is before
// every EVSE is up.
func TestStart_everestEndsBeforeItIsReady(t *testing.T) {
	t.Parallel()

	runtime := newRuntime(nil)
	cfg := testConfig(t, runtime, nil)

	cfg.Dial = func(context.Context) (station.Bus, error) {
		if runtime.starts() > oneStart {
			return testutil.NewBus(twoEVSEs), nil
		}

		runtime.exit()

		return newFakeBus(), nil // never ready
	}

	vevse, err := station.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()

	err = errors.Join(vevse.Start(ctx), vevse.Stop(ctx))
	if err != nil {
		t.Fatal(err)
	}

	if got := runtime.starts(); got != twice {
		t.Errorf("EVerest started %d times, want 2", got)
	}
}

// startStep is a start of the station with a database of an earlier one.
type startStep struct {
	name  string
	url   string
	relay bool
	keeps bool // the database
}

func startSteps() []startStep {
	const (
		oldURL = "ws://localhost:8180/"
		newURL = "ws://localhost:9000/"
	)

	return []startStep{
		{name: "no known profile", url: oldURL, relay: false, keeps: false},
		{name: "same profile", url: oldURL, relay: false, keeps: true},
		{name: "new address", url: newURL, relay: false, keeps: false},
		{name: "with the relay", url: newURL, relay: true, keeps: true},
		{name: "relay to another CSMS", url: oldURL, relay: true, keeps: false},
		{name: "without the relay", url: oldURL, relay: false, keeps: true},
	}
}

// EVerest reads the address of the CSMS only when it makes its device model
// (docs/upstream.md). So a changed profile needs a new one, and any other
// start keeps what the CSMS configured.
func TestStart_changedSettings(t *testing.T) {
	t.Parallel()

	cfg := testConfig(t, newRuntime(nil), nil)
	cfg.Dial = func(context.Context) (station.Bus, error) {
		return testutil.NewBus(twoEVSEs), nil
	}

	err := os.MkdirAll(cfg.Dir, folderMode)
	if err != nil {
		t.Fatal(err)
	}

	for _, step := range startSteps() {
		cfg.Relay, cfg.Profile.CSMSURL = step.relay, step.url

		if keeps := keepsDatabase(t, cfg); keeps != step.keeps {
			t.Errorf("%s: database kept: %t, want %t",
				step.name, keeps, step.keeps)
		}
	}
}

// A start that fails while it writes its files is no changed profile. The next
// start keeps what the CSMS configured.
func TestStart_failedWriteKeepsDatabase(t *testing.T) {
	t.Parallel()

	cfg := testConfig(t, newRuntime(nil), nil)
	cfg.Dial = func(context.Context) (station.Bus, error) {
		return testutil.NewBus(twoEVSEs), nil
	}

	_ = managerOf(t, cfg)
	config := filepath.Join(cfg.Dir, "config.yaml")

	// A folder in the place of a file makes the write fail.
	err := errors.Join(os.Remove(config),
		os.MkdirAll(filepath.Join(config, "x"), folderMode))
	if err != nil {
		t.Fatal(err)
	}

	vevse, err := station.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.Start(t.Context())
	if err == nil {
		t.Fatal("Start with a folder at config.yaml: want an error")
	}

	err = os.RemoveAll(config)
	if err != nil {
		t.Fatal(err)
	}

	if !keepsDatabase(t, cfg) {
		t.Error("the database is gone after a failed start")
	}
}

// keepsDatabase writes a database of an earlier start, starts and stops the
// station, and reports whether the database is still there.
func keepsDatabase(t *testing.T, cfg station.Config) bool {
	t.Helper()

	database := filepath.Join(cfg.Dir, "device_model_storage.db")

	err := os.WriteFile(database, []byte("db"), ownFileMode)
	if err != nil {
		t.Fatal(err)
	}

	_ = managerOf(t, cfg)

	_, err = os.Stat(database)

	return err == nil
}
