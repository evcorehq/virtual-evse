//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package station_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/evcorehq/virtual-evse/internal/testutil"
	"github.com/evcorehq/virtual-evse/station"
)

const (
	heartbeat1 = `[2,"h1","Heartbeat",{}]`
	heartbeat2 = `[2,"h2","Heartbeat",{}]`
	sentHeader = "2026-12-21T12:00:00Z: ChargePoint>CentralSystem Heartbeat "
)

// rebootable returns a started station whose bus can be used again after a
// reboot, and the log writer of its folder.
func rebootable(
	t *testing.T,
) (*station.Station, *fakeRuntime, func(file, text string)) {
	t.Helper()

	dir := t.TempDir()
	stations := testutil.NewStations(dir)
	bus := testutil.NewBus(twoEVSEs)

	write := func(file, text string) {
		err := stations.LogMessage(stationID, file, sentHeader, text)
		if err != nil {
			t.Fatal(err)
		}
	}

	write("before", `[2,"old","Heartbeat",{}]`)

	runtime := newRuntime(nil)
	cfg := testConfig(t, runtime, newFakeBus())
	cfg.Dir = filepath.Join(dir, stationID)
	cfg.Dial = func(context.Context) (station.Bus, error) { return bus, nil }

	vevse, err := station.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	return vevse, runtime, write
}

func expectText(t *testing.T, messages <-chan station.Message, want string) {
	t.Helper()

	got := <-messages
	if got.Text != want || !got.Sent {
		t.Errorf("got %+v, want %s", got, want)
	}
}

func expectClosed[Item any](t *testing.T, items <-chan Item) {
	t.Helper()

	item, open := <-items
	if open {
		t.Errorf("the channel is still open: %v", item)
	}
}

func TestReboot_endsEventsAndKeepsMessages(t *testing.T) {
	t.Parallel()

	vevse, runtime, write := rebootable(t)

	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()

	write("boot1", heartbeat1)

	messages, err := vevse.Messages(ctx)
	if err != nil {
		t.Fatal(err)
	}

	// The message of an earlier start is not part of this one.
	expectText(t, messages, heartbeat1)

	events, err := vevse.Events(ctx)
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.Reboot(ctx)
	if err != nil {
		t.Fatal(err)
	}

	expectClosed(t, events)

	write("boot2", heartbeat2)

	expectText(t, messages, heartbeat2)

	// The station logs its last messages while it stops.
	runtime.onStop = func() { write("boot2", heartbeat1) }

	err = vevse.Stop(ctx)
	if err != nil {
		t.Fatal(err)
	}

	expectText(t, messages, heartbeat1)

	expectClosed(t, messages)
}

func TestReboot_notRunning(t *testing.T) {
	t.Parallel()

	vevse, err := station.New(testConfig(t, newRuntime(nil), newFakeBus()))
	if err != nil {
		t.Fatal(err)
	}

	if !errors.Is(vevse.Reboot(t.Context()), station.ErrNotRunning) {
		t.Error("Reboot: want ErrNotRunning")
	}

	_, err = vevse.Messages(t.Context())
	if !errors.Is(err, station.ErrNotRunning) {
		t.Errorf("Messages: got %v, want ErrNotRunning", err)
	}
}

func TestReboot_failureStopsTheStation(t *testing.T) {
	t.Parallel()

	runtime := newRuntime(nil)
	cfg := testConfig(t, runtime, newFakeBus(readyModules()...))

	vevse, err := station.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	err = vevse.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	messages, err := vevse.Messages(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	runtime.mu.Lock()
	runtime.startErr = errFake
	runtime.mu.Unlock()

	if !errors.Is(vevse.Reboot(t.Context()), errFake) {
		t.Error("Reboot: want errFake")
	}

	expectClosed(t, messages)

	if !errors.Is(vevse.Unplug(evse1), station.ErrNotRunning) {
		t.Error("Unplug: want ErrNotRunning")
	}
}
