//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package fleet_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/fleet"
	"github.com/evcorehq/virtual-evse/machine"
)

const (
	thirdID  = "cp003"
	three    = 3
	memory   = 16 << 30
	fullCPU  = 1.0
	oneByte  = 1
	calmText = "charging: 0 completed, 0 failed, 0 ended"
	busyText = "0 completed, 0 failed, 0 ended: stopped, the machine is " +
		"busy: CPU at 100%, 16.0 GB free"
	// patience is longer than the guard waits before it stops a station.
	patience = 16 * time.Second
	// aLook is the time between two looks at the machine.
	aLook = 5 * time.Second
)

var errLook = errors.New("no docker")

// set changes the load of the machine.
func (b *bench) set(cpu float64, free int64) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.load = machine.Load{CPUs: once, CPU: cpu, Memory: memory, Free: free}
}

// guardPlan starts three stations within the ramp.
func guardPlan(t *testing.T, ramp time.Duration) fleet.Plan {
	t.Helper()

	plan := testPlan(t, charge, once)
	plan.Count, plan.Ramp = three, ramp

	return plan
}

// The newest station stops first, and the last one never.
func TestGuard_stopsTheNewest(t *testing.T) {
	t.Parallel()

	runFleet(t, guardPlan(t, never), friendly(), nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Second)
			group.set(fullCPU, memory)

			after(patience)
			group.want(t, firstID, calmText)
			group.want(t, secondID, calmText)
			group.want(t, thirdID, "stopped: "+busyText)

			after(time.Minute)
			group.want(t, firstID, calmText)
			group.want(t, secondID, "stopped: "+busyText)

			err := group.Do(t.Context(), stepOf(t, unplug), thirdID)
			if !errors.Is(err, fleet.ErrNotUp) {
				t.Errorf("action on a stopped station: %v", err)
			}

			after(time.Hour)
			group.want(t, firstID, oneDone)

			if !group.Status().Finished {
				t.Error("the fleet has not finished")
			}
		})
}

// A short peak stops nothing.
func TestGuard_shortPeak(t *testing.T) {
	t.Parallel()

	runFleet(t, guardPlan(t, never), friendly(), nil,
		func(t *testing.T, group *bench) {
			t.Helper()

			for range three {
				group.set(fullCPU, memory)
				after(twoTimes*aLook - time.Second)
				group.set(never, memory)
				after(aLook + time.Second)
			}

			group.want(t, thirdID, calmText)
		})
}

// While the machine is busy no station starts.
func TestGuard_holdsNewStations(t *testing.T) {
	t.Parallel()

	runFleet(t, guardPlan(t, twoTimes*aLook), friendly(), nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Second)
			group.set(fullCPU, memory)
			after(twoTimes * aLook)

			const waits = "waiting: 0 completed, 0 failed, 0 ended"

			group.want(t, thirdID, waits)
			group.set(never, memory)
			after(aLook)
			group.want(t, thirdID, calmText)
		})
}

// Stations that wait give up before one that runs has to stop.
func TestGuard_givesUpWaiting(t *testing.T) {
	t.Parallel()

	runFleet(t, guardPlan(t, time.Hour), friendly(), nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Second)
			group.set(never, oneByte) // the memory ends: no patience
			after(aLook)

			group.wantNeverStarted(t, secondID)
			group.wantNeverStarted(t, thirdID)
			group.want(t, firstID, calmText)
		})
}

func (b *bench) wantNeverStarted(t *testing.T, stationID string) {
	t.Helper()

	got := b.station(t, stationID)
	if got.State != fleet.Stopped ||
		!strings.HasPrefix(got.Error, "not started, ") {
		t.Errorf("%s: %+v", stationID, got)
	}

	if b.fake(stationID) != nil {
		t.Errorf("%s started", stationID)
	}
}

// A station that is done stops first, and stays done.
func TestGuard_stopsDoneStationsFirst(t *testing.T) {
	t.Parallel()

	const (
		ramp = 12 * time.Minute
		// The first station is done then, and the last one charges.
		inBetween = 11 * time.Minute
	)

	runFleet(t, guardPlan(t, ramp), friendly(), nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(inBetween)
			group.set(fullCPU, memory)
			after(patience)

			group.want(t, firstID, oneDone)

			err := group.Do(t.Context(), stepOf(t, plugIn), firstID)
			if !errors.Is(err, fleet.ErrNotUp) {
				t.Errorf("action on a stopped station: %v", err)
			}

			group.want(t, thirdID, calmText)
		})
}

// Without a reading the fleet goes on, and says so once.
func TestGuard_cannotRead(t *testing.T) {
	t.Parallel()

	runFleet(t, guardPlan(t, never), friendly(), nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Second)
			group.mu.Lock()
			group.noLoad = errLook
			group.mu.Unlock()

			after(time.Hour)
			group.want(t, thirdID, oneDone)

			notes := slices.DeleteFunc(texts(group.Status().Log),
				func(text string) bool {
					return !strings.Contains(text, "no guard: ")
				})
			if len(notes) != once {
				t.Errorf("notes %q", notes)
			}
		})
}

// Stations that queue for their start are held too.
func TestGuard_holdsQueuedStations(t *testing.T) {
	t.Parallel()

	const (
		stations = 40
		together = 16
		launch   = 20 * time.Second
	)

	plan := guardPlan(t, never)
	plan.Count = stations

	runFleet(t, plan, friendly(), nil, func(t *testing.T, group *bench) {
		t.Helper()
		group.mu.Lock()
		group.slow = launch
		group.mu.Unlock()

		after(time.Second)
		group.set(fullCPU, memory)
		after(time.Minute)

		group.mu.Lock()
		defer group.mu.Unlock()

		if got := len(group.fakes); got > together {
			t.Errorf("%d stations started, want at most %d", got, together)
		}
	})
}

// A station that has failed still needs memory, so it stops first.
func TestGuard_stopsFailedStationsFirst(t *testing.T) {
	t.Parallel()

	const (
		ramp    = 30 * time.Second
		allFail = 3 * time.Minute
		noBoot  = "failed: 0 completed, 0 failed, 0 ended: " +
			"the CSMS did not accept BootNotification"
	)

	runFleet(t, guardPlan(t, ramp), friendly(), nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Second)
			group.mu.Lock()
			group.csms.boot = "" // no answer to the next stations
			group.mu.Unlock()

			after(allFail)
			group.want(t, thirdID, noBoot)
			group.set(fullCPU, memory)
			after(patience)

			// It stops, and keeps the reason of its failure.
			group.want(t, thirdID, noBoot)

			if !group.fake(thirdID).isStopped() {
				t.Error("the station that failed still runs")
			}

			group.want(t, firstID, calmText)
		})
}

func (f *fakeStation) isStopped() bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.closed
}
