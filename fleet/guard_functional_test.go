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
	thirdID   = "cp003"
	three     = 3
	memory    = 16 << 30
	fullCPU   = 1.0
	oneByte   = 1
	isStopped = "stopped: "
	calmText  = "charging: 0 completed, 0 failed, 0 ended"
	busyText  = "0 completed, 0 failed, 0 ended: stopped, the machine is " +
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
			group.want(t, thirdID, isStopped+busyText)

			after(time.Minute)
			group.want(t, firstID, calmText)
			group.want(t, secondID, isStopped+busyText)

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

	slow := newBench(friendly(), nil)
	slow.slow = launch

	runBench(t, plan, slow, func(t *testing.T, group *bench) {
		t.Helper()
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
			group.answerBoot("") // no answer to the next stations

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

// The order is: failed, done, and then the newest one that works (ADR 0021).
func TestGuard_order(t *testing.T) {
	t.Parallel()

	const (
		stations = 4
		ramp     = 20 * time.Minute // a start every 5 minutes
		// The first station is done after 10 minutes. The last two charge.
		later    = 14 * time.Minute
		fourthID = "cp004"
	)

	plan := guardPlan(t, ramp)
	plan.Count = stations

	runFleet(t, plan, friendly(), nil, func(t *testing.T, group *bench) {
		t.Helper()
		after(time.Minute)
		group.answerBoot("") // the second station fails
		after(ramp / stations)
		group.answerBoot(friendly().boot)
		after(later - ramp/stations + time.Minute)
		group.set(fullCPU, memory)

		for _, stationID := range []string{secondID, firstID, fourthID} {
			wasStopped := group.fake(stationID).isStopped()

			after(patience - time.Second)

			if wasStopped || !group.fake(stationID).isStopped() {
				t.Errorf("%s did not stop in its turn", stationID)
			}
		}

		group.want(t, thirdID, calmText)
	})
}

// answerBoot sets the answer to the BootNotification of the next stations.
func (b *bench) answerBoot(answer string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.csms.boot = answer
}

// A station that stopped by itself needs nothing, so the guard goes on to one
// that does.
func TestGuard_skipsStoppedStations(t *testing.T) {
	t.Parallel()

	runFleet(t, guardPlan(t, never), friendly(), nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Second)
			group.fake(firstID).stop()
			after(time.Second)
			group.set(fullCPU, memory)
			after(patience)
			group.want(t, thirdID, isStopped+busyText)
		})
}

// The same goes for a station that the CSMS did not accept before.
func TestGuard_skipsFailedStationsThatStopped(t *testing.T) {
	t.Parallel()

	const (
		ramp    = 30 * time.Second
		allFail = 3 * time.Minute
	)

	runFleet(t, guardPlan(t, ramp), friendly(), nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Second)
			group.answerBoot("") // the next two stations fail
			after(allFail)
			group.fake(thirdID).stop()
			after(time.Second)
			group.set(fullCPU, memory)
			after(patience)

			if !group.fake(secondID).isStopped() {
				t.Error("the guard stopped a station that had stopped")
			}
		})
}

// A station that did not start has nothing to stop: halt would panic.
func TestGuard_skipsFailedLaunches(t *testing.T) {
	t.Parallel()

	runFleet(t, guardPlan(t, never), friendly(), errLaunch,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Second)
			group.set(fullCPU, memory)
			after(patience)
			group.want(t, thirdID, isStopped+busyText)
		})
}

// A station that starts makes the machine busy for a while, so nothing stops
// then.
func TestGuard_waitsForStarts(t *testing.T) {
	t.Parallel()

	slow := newBench(friendly(), nil)
	slow.slow = time.Minute
	slow.set(never, memory)

	plan := guardPlan(t, twoTimes*time.Minute)

	runBench(t, plan, slow, func(t *testing.T, group *bench) {
		t.Helper()
		// The second station starts after 40 s, for a minute.
		after(time.Minute + time.Second)
		group.set(fullCPU, memory)
		after(patience + aLook)
		group.want(t, firstID, calmText)

		if group.station(t, secondID).State != fleet.Starting {
			t.Error("the second station does not start any more")
		}
	})
}

func (f *fakeStation) isStopped() bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.closed
}
