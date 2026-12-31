//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package fleet_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/evcorehq/virtual-evse/chance"
	"github.com/evcorehq/virtual-evse/fleet"
)

// bootTime is how long a slow reboot takes.
const bootTime = time.Minute

// A charge can be shorter than a pause or a fault. The session ends all the
// same.
func TestRandom_shortCharge(t *testing.T) {
	t.Parallel()

	const (
		sessions = 20
		short    = "plug-in\ntoken\nwait 1m\nunplug"
		want     = "done: 0 completed, 0 failed, 20 ended"
	)

	for name, random := range map[string]chance.Table{
		"fault":         {chance.CarFault: always},
		"pause, unplug": {chance.CarPause: always, chance.UnplugEarly: always},
		"loss, reboot":  {chance.NetworkLoss: always, chance.Reboot: always},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			plan := testPlan(t, short, sessions)
			plan.Random = random

			runFleet(t, plan, friendly(), nil,
				func(t *testing.T, group *bench) {
					t.Helper()
					after(sessions * time.Hour)
					group.want(t, firstID, want)
				})
		})
	}
}

// fail makes the next action of that name fail.
func (f *fakeStation) fail(action string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.failNext = action
}

// slowReboot makes each reboot take some time.
func (f *fakeStation) slowReboot() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.bootTime = bootTime
}

// awaitEvent waits until the first station has a random event, which is what
// it does after "plug-in" and "token".
func awaitEvent(group *bench) {
	after(time.Second)

	for strings.Count(group.fake(firstID).actions(), comma) < twoTimes {
		after(time.Second)
	}
}

// An event can fail after the end of its session. The log has the reason.
func TestRandom_failsLate(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		kind   chance.Kind
		action string
		byHand string // what happens before the action fails
	}{
		"network": {chance.NetworkLoss, "network-up", reboot},
		"car":     {chance.CarFault, unplug, resume},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			runWith(t, []chance.Kind{test.kind},
				func(t *testing.T, group *bench) {
					t.Helper()
					awaitEvent(group)
					group.fake(firstID).fail(test.action)
					group.do(t, test.byHand, firstID)
					after(time.Hour)

					group.wantLog(t, test.action+" failed: ")
				})
		})
	}
}

// wantLog checks that the log of the fleet has a text.
func (b *bench) wantLog(t *testing.T, text string) {
	t.Helper()

	log := fmt.Sprint(texts(b.Status().Log))
	if !strings.Contains(log, text) {
		t.Errorf("log = %s, want %q", log, text)
	}
}

// The end of the fleet is not a failure of the reboot that runs.
func TestRandom_fleetEndsDuringAReboot(t *testing.T) {
	t.Parallel()

	var group *bench

	runWith(t, []chance.Kind{chance.Reboot},
		func(t *testing.T, running *bench) {
			t.Helper()

			group = running

			after(time.Second)
			group.fake(firstID).slowReboot()
			awaitEvent(group)
		})

	log := fmt.Sprint(texts(group.Status().Log))
	if strings.Contains(log, "failed") {
		t.Errorf("log = %s", log)
	}
}

// A station that stops before the CSMS accepts it does not blame the CSMS.
func TestRun_stopsBeforeItsBoot(t *testing.T) {
	t.Parallel()

	answers := friendly()
	answers.boot = ""

	runFleet(t, testPlan(t, charge, once), answers, nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Second)
			group.fake(firstID).stop()
			after(time.Second)
			group.want(t, firstID,
				"failed: 0 completed, 0 failed, 0 ended: the station stopped")
		})
}

// The end of the context is the end of the fleet, whatever ends it.
func TestRun_deadline(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		group := newBench(friendly(), nil)

		var err error

		group.Fleet, err = fleet.New(fleet.Config{
			Plan: guardPlan(t, never), Launch: group.start, Operator: nil,
			Machine: group.look, Stop: group.halt,
		})
		if err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()

		group.Run(ctx)
		synctest.Wait()
		group.want(t, firstID, calmText)
	})
}

// A script can leave its car at the station. The next session needs the bay.
func TestRun_scriptWithoutUnplug(t *testing.T) {
	t.Parallel()

	runFleet(t, testPlan(t, "plug-in\ntoken", twoTimes), friendly(), nil,
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Hour)

			const session = "plug-in, token EC000001, unplug"

			group.wantActions(t, firstID, session+comma+session)
		})
}

// The log keeps the newest entries of a fleet that runs for long.
func TestStatus_longLog(t *testing.T) {
	t.Parallel()

	const (
		sessions = 300
		most     = 200
	)

	plan := testPlan(t, charge, sessions)
	plan.Random = chance.Table{chance.CarPause: always}

	runFleet(t, plan, friendly(), nil, func(t *testing.T, group *bench) {
		t.Helper()
		after(sessions * time.Hour)

		if got := len(group.Status().Log); got != most {
			t.Errorf("%d entries, want %d", got, most)
		}
	})
}
