// SPDX-License-Identifier: MIT

package fleet

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/evcorehq/virtual-evse/chance"
	"github.com/evcorehq/virtual-evse/script"
	"github.com/evcorehq/virtual-evse/station"
)

// Times of the random events, in the time of the script.
const (
	// cardRetry is the time from the wrong card to the right one.
	cardRetry = 5 * time.Second
	// pauseTime is how long a car-pause lasts.
	pauseTime = time.Minute
	// lossTime is how long a network-loss lasts.
	lossTime = 30 * time.Second
	// faultTime is the time from a car-fault until the car leaves.
	faultTime = 10 * time.Second
	// never is the moment after the last event.
	never = time.Duration(math.MaxInt64)
)

// wrongCard is a card that no fleet has.
const wrongCard = "DEADBEEF"

// reader is the station of a session with a wrong card: the first token is
// preceded by an unknown one.
type reader struct {
	*bay

	before func() error
	once   sync.Once
}

func (r *reader) PresentToken(evse int, token station.Token) error {
	var err error

	r.once.Do(func() { err = r.before() })

	if err != nil {
		return err
	}

	return r.bay.PresentToken(evse, token)
}

// reader returns the station of the session.
//
//nolint:ireturn // with or without a wrong card
func (c *charger) reader(
	ctx context.Context,
	events []chance.Event,
) script.Station {
	if len(events) == none || events[none].Kind != chance.WrongCard {
		return c.bay
	}

	return &reader{
		bay: c.bay, once: sync.Once{},
		before: func() error {
			c.noteEvent(chance.WrongCard)

			err := c.bay.PresentToken(onlyEVSE, station.Token{
				Value: wrongCard, Type: station.TokenISO14443,
			})
			if err != nil {
				return err
			}

			return c.fleet.clock.Wait(ctx, cardRetry)
		},
	}
}

// disturb makes the random events happen while the car charges, until ctx
// ends. A reboot goes on until outer ends.
func (c *charger) disturb(
	outer, ctx context.Context,
	events []chance.Event,
) *sync.WaitGroup {
	var running sync.WaitGroup

	running.Go(func() {
		err := c.happenAll(outer, ctx, events)
		if err != nil && ctx.Err() == nil {
			c.endWith(err)
		}
	})

	return &running
}

// happenAll waits for the charge, and then for the moment of each event.
func (c *charger) happenAll(
	outer, ctx context.Context,
	events []chance.Event,
) error {
	err := c.ledger.awaitStart(ctx)
	if err != nil {
		return err
	}

	charge := float64(chargingTime(c.car.Script))

	var spent time.Duration

	for index, event := range events {
		due := momentOf(events, index, charge)

		err = c.fleet.clock.Wait(ctx, due-spent)
		if err != nil {
			return err //nolint:wrapcheck // the session is over
		}

		room := momentOf(events, index+one, charge) - due

		took, err := c.happen(outer, ctx, event.Kind, room)
		if err != nil {
			return fmt.Errorf("%s: %w", event.Kind, err)
		}

		spent = due + took
	}

	return nil
}

// momentOf returns when an event is due, in the time of the script since the
// start of the charge. After the last one nothing is due.
func momentOf(
	events []chance.Event, index int, charge float64,
) time.Duration {
	if index == len(events) {
		return never
	}

	return time.Duration(events[index].At * charge)
}

// happen makes one event happen. It returns the time of the script that the
// event took, which is at most room: the next event keeps its moment.
func (c *charger) happen(
	outer, ctx context.Context,
	kind chance.Kind,
	room time.Duration,
) (time.Duration, error) {
	if kind == chance.WrongCard {
		return none, nil // it is over, see reader
	}

	c.noteEvent(kind)

	//nolint:exhaustive // happenLast does the others
	switch kind {
	case chance.CarPause:
		took := min(pauseTime, room)

		return took, c.pauseCar(ctx, took)
	case chance.NetworkLoss:
		took := min(lossTime, room)

		return took, c.loseNetwork(outer, ctx, took)
	default:
		return none, c.happenLast(outer, kind)
	}
}

// pauseCar makes the car stop charging for a while.
func (c *charger) pauseCar(ctx context.Context, took time.Duration) error {
	err := c.bay.Pause(onlyEVSE)
	if err != nil {
		return err
	}

	err = c.fleet.clock.Wait(ctx, took)
	if err != nil {
		return err //nolint:wrapcheck // the session is over
	}

	return c.bay.Resume(onlyEVSE)
}

// loseNetwork cuts the network for a while. It brings the network back also
// when the session ends before, since the CSMS must get its last messages.
func (c *charger) loseNetwork(
	outer, ctx context.Context, took time.Duration,
) error {
	err := c.bay.NetworkDown()
	if err != nil {
		return err
	}

	waitErr := c.fleet.clock.Wait(ctx, took)

	err = c.bay.NetworkUp()
	if err != nil {
		if ctx.Err() != nil {
			c.noteFailure(outer, "network-up", err)
		}

		return err
	}

	return waitErr //nolint:wrapcheck // nil, or the session is over
}

// happenLast makes an event happen that ends the session.
func (c *charger) happenLast(
	outer context.Context,
	kind chance.Kind,
) error {
	//nolint:exhaustive // happen does the others
	switch kind {
	case chance.Reboot:
		ctx, cancel := context.WithTimeout(outer, bootLimit)
		defer cancel()

		err := c.bay.rebootAfter(ctx, c.endSession)
		if err != nil {
			c.noteFailure(outer, string(kind), err)
		}

		return err
	case chance.CarFault:
		return c.breakCar(outer)
	default:
		err := c.bay.Unplug(onlyEVSE)
		if err == nil {
			c.endSession()
		}

		return err
	}
}

// breakCar makes the car leak current. That ends the script, so that the car
// leaves some time later, and not when the script says so.
func (c *charger) breakCar(outer context.Context) error {
	err := c.bay.CarFault(onlyEVSE)
	if err != nil {
		return err
	}

	c.endSession()

	err = c.fleet.clock.Wait(outer, faultTime)
	if err != nil {
		return err //nolint:wrapcheck // the fleet is over
	}

	err = c.bay.Unplug(onlyEVSE)
	if err != nil {
		c.noteFailure(outer, "unplug", err)
	}

	return err
}

// noteFailure logs an error that comes after the end of the session, which
// cannot have it any more. The end of the fleet is no failure, but a station
// can stop because of the error.
func (c *charger) noteFailure(outer context.Context, what string, err error) {
	if outer.Err() == nil || errors.Is(context.Cause(outer), errStopped) {
		c.note(what + " failed: " + err.Error())
	}
}

func (c *charger) noteEvent(kind chance.Kind) {
	c.note("event: " + string(kind))
}

// chargingTime returns how long the script waits between the first token and
// the end of the charge.
func chargingTime(steps script.Script) time.Duration {
	start := slices.IndexFunc(steps, func(step script.Step) bool {
		return step.Action == script.Token
	})
	if start < none {
		return none
	}

	var total time.Duration

	for _, step := range steps[start:] {
		if step.Action == script.Unplug || step.Action == script.Reboot {
			break
		}

		if step.Action == script.Wait {
			total += step.Duration
		}
	}

	return total
}
