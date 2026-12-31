// SPDX-License-Identifier: MIT

package fleet

import (
	"context"
	"sync"

	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/fault"
	"github.com/evcorehq/virtual-evse/script"
	"github.com/evcorehq/virtual-evse/station"
)

// bay is the parking bay of a station: it knows whether a car is plugged
// in. A script and an action by hand can cross, so it skips what makes no
// sense then, such as "unplug" without a car. No other action runs during a
// reboot.
type bay struct {
	station Station
	// skipped is told the action that was skipped.
	skipped func(action script.Action)

	power sync.RWMutex // held for writing during a reboot

	mu      sync.Mutex
	plugged bool
}

var _ script.Station = (*bay)(nil)

func (b *bay) PlugIn(evse int) error {
	return b.act(func() error {
		if b.plugged {
			b.skipped(script.PlugIn)

			return nil
		}

		err := b.station.PlugIn(evse)
		b.plugged = err == nil

		return err //nolint:wrapcheck // as is
	})
}

func (b *bay) Unplug(evse int) error {
	return b.withCar(script.Unplug, func() error {
		err := b.station.Unplug(evse)
		b.plugged = err != nil

		return err //nolint:wrapcheck // as is
	})
}

func (b *bay) SetDemand(evse int, demand carsim.Demand) error {
	return b.act(func() error { // without a car it is for the next one
		return b.station.SetDemand(evse, demand)
	})
}

func (b *bay) Pause(evse int) error {
	return b.withCar(script.Pause, func() error {
		return b.station.Pause(evse)
	})
}

func (b *bay) Resume(evse int) error {
	return b.withCar(script.Resume, func() error {
		return b.station.Resume(evse)
	})
}

func (b *bay) CarFault(evse int) error {
	return b.withCar(script.CarFault, func() error {
		return b.station.CarFault(evse)
	})
}

func (b *bay) RaiseFault(evse int, kind fault.Fault) error {
	b.power.RLock()
	defer b.power.RUnlock()

	return b.station.RaiseFault(evse, kind) //nolint:wrapcheck // as is
}

func (b *bay) ClearFault(evse int, kind fault.Fault) error {
	b.power.RLock()
	defer b.power.RUnlock()

	return b.station.ClearFault(evse, kind) //nolint:wrapcheck // as is
}

func (b *bay) DegradeNetwork(network station.Network) error {
	b.power.RLock()
	defer b.power.RUnlock()

	return b.station.DegradeNetwork(network) //nolint:wrapcheck // as is
}

func (b *bay) NetworkDown() error {
	b.power.RLock()
	defer b.power.RUnlock()

	return b.station.NetworkDown() //nolint:wrapcheck // as is
}

func (b *bay) NetworkUp() error {
	b.power.RLock()
	defer b.power.RUnlock()

	return b.station.NetworkUp() //nolint:wrapcheck // as is
}

func (b *bay) PresentToken(evse int, token station.Token) error {
	b.power.RLock()
	defer b.power.RUnlock()

	return b.station.PresentToken(evse, token) //nolint:wrapcheck // as is
}

// Reboot reboots the station. The car is gone afterwards.
func (b *bay) Reboot(ctx context.Context) error {
	return b.rebootAfter(ctx, func() {})
}

func (b *bay) Events(ctx context.Context) (<-chan station.Event, error) {
	b.power.RLock()
	defer b.power.RUnlock()

	return b.station.Events(ctx) //nolint:wrapcheck // as is
}

// rebootAfter reboots the station. It calls before once no other action can
// run.
func (b *bay) rebootAfter(ctx context.Context, before func()) error {
	b.power.Lock()
	defer b.power.Unlock()

	before()

	b.mu.Lock()
	b.plugged = false
	b.mu.Unlock()

	return b.station.Reboot(ctx) //nolint:wrapcheck // as is
}

// clear unplugs the car, if there is one, after a reboot that runs.
func (b *bay) clear() error {
	return b.act(func() error {
		if !b.plugged {
			return nil
		}

		b.plugged = false

		return b.station.Unplug(onlyEVSE)
	})
}

// withCar acts on the car, if there is one.
func (b *bay) withCar(action script.Action, act func() error) error {
	return b.act(func() error {
		if !b.plugged {
			b.skipped(action)

			return nil
		}

		return act()
	})
}

// act does something with the car, outside a reboot.
func (b *bay) act(change func() error) error {
	b.power.RLock()
	defer b.power.RUnlock()

	b.mu.Lock()
	defer b.mu.Unlock()

	return change()
}
