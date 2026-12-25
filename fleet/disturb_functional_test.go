//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package fleet_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/chance"
)

// always is the chance of an event that happens in every session.
const always = 100

// runWith runs one session per station, in which each event happens.
func runWith(
	t *testing.T,
	kinds []chance.Kind,
	check func(t *testing.T, group *bench),
) {
	t.Helper()

	plan := testPlan(t, charge, normal)
	plan.Random = chance.Table{}

	for _, kind := range kinds {
		plan.Random[kind] = always
	}

	runFleet(t, plan, friendly(), nil, check)
}

func TestRandom_eachEvent(t *testing.T) {
	t.Parallel()

	const (
		completed = "done: 1 completed, 0 failed, 0 ended"
		ended     = "done: 0 completed, 0 failed, 1 ended"
		start     = "plug-in, token EC000001, "
	)

	for kind, want := range map[chance.Kind]struct{ state, actions string }{
		chance.WrongCard: {
			completed, "plug-in, token DEADBEEF, token EC000001, unplug",
		},
		chance.UnplugEarly: {ended, start + unplug},
		chance.CarPause:    {completed, start + "pause, resume, unplug"},
		chance.NetworkLoss: {
			completed, start + "network-down, network-up, unplug",
		},
		chance.CarFault: {ended, start + "car-fault, unplug"},
		chance.Reboot:   {ended, start + "reboot"},
	} {
		runWith(t, []chance.Kind{kind}, func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Hour)
			group.want(t, firstID, want.state)
			group.wantActions(t, firstID, want.actions)

			log := fmt.Sprint(texts(group.Status().Log))
			if !strings.Contains(log, "cp001 event: "+string(kind)) {
				t.Errorf("%s: log = %s", kind, log)
			}
		})
	}
}

func TestRandom_severalInOneSession(t *testing.T) {
	t.Parallel()

	runWith(t, []chance.Kind{
		chance.WrongCard, chance.CarPause, chance.UnplugEarly,
	}, func(t *testing.T, group *bench) {
		t.Helper()
		after(time.Hour)
		group.want(t, firstID, "done: 0 completed, 0 failed, 1 ended")

		actions := group.fake(firstID).actions()
		if !strings.HasPrefix(actions,
			"plug-in, token DEADBEEF, token EC000001") ||
			!strings.HasSuffix(actions, unplug) {
			t.Errorf("actions = %s", actions)
		}
	})
}

// TestRandom_networkComesBack stops a fleet in the middle of a network loss:
// the CSMS must still get the last messages.
func TestRandom_networkComesBack(t *testing.T) {
	t.Parallel()

	runWith(t, []chance.Kind{chance.NetworkLoss, chance.UnplugEarly},
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Hour)

			actions := group.fake(firstID).actions()
			if strings.Count(actions, "network-down") !=
				strings.Count(actions, "network-up") {
				t.Errorf("actions = %s", actions)
			}
		})
}

func TestRandom_happensDuringTheCharge(t *testing.T) {
	t.Parallel()

	runWith(t, []chance.Kind{chance.UnplugEarly},
		func(t *testing.T, group *bench) {
			t.Helper()

			const (
				early = 29 * time.Second // 5% of 10 minutes is 30 s
				late  = 9*time.Minute + time.Second
			)

			after(early)
			group.wantActions(t, firstID, "plug-in, token EC000001")
			after(late - early)
			group.wantActions(t, firstID, "plug-in, token EC000001, unplug")
		})
}

func TestRandom_failedEvent(t *testing.T) {
	t.Parallel()

	runWith(t, []chance.Kind{chance.CarPause},
		func(t *testing.T, group *bench) {
			t.Helper()
			after(time.Second)

			fake := group.fake(firstID)

			fake.mu.Lock()
			fake.failNext = pause
			fake.mu.Unlock()

			after(time.Hour)

			if got := group.station(t, firstID); got.Failed != normal ||
				!strings.HasPrefix(got.Error, "car-pause: ") {
				t.Errorf("%+v", got)
			}
		})
}
