// SPDX-License-Identifier: MIT

package fleet

import (
	"context"
	"fmt"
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

	charge := chargingTime(c.car.Script)

	var spent time.Duration

	for _, event := range events {
		due := time.Duration(event.At * float64(charge))

		err = c.fleet.clock.Wait(ctx, max(none, due-spent))
		if err != nil {
			return err //nolint:wrapcheck // the session is over
		}

		took, err := c.happen(outer, ctx, event.Kind)
		if err != nil {
			return fmt.Errorf("%s: %w", event.Kind, err)
		}

		spent = max(spent, due) + took
	}

	return nil
}

// happen makes one event happen. It returns the time of the script that the
// event took.
func (c *charger) happen(
	outer, ctx context.Context,
	kind chance.Kind,
) (time.Duration, error) {
	if kind == chance.WrongCard {
		return none, nil // it is over, see reader
	}

	c.noteEvent(kind)

	//nolint:exhaustive // happenLast does the others
	switch kind {
	case chance.CarPause:
		return pauseTime, c.inTurn(ctx, c.bay.Pause, pauseTime, c.bay.Resume)
	case chance.NetworkLoss:
		return lossTime, c.loseNetwork(ctx)
	default:
		return none, c.happenLast(outer, ctx, kind)
	}
}

// loseNetwork cuts the network for a while. It brings the network back also
// when the session ends before, since the CSMS must get its last messages.
func (c *charger) loseNetwork(ctx context.Context) error {
	err := c.bay.NetworkDown()
	if err != nil {
		return err
	}

	waitErr := c.fleet.clock.Wait(ctx, lossTime)

	err = c.bay.NetworkUp()
	if err != nil {
		return err
	}

	return waitErr //nolint:wrapcheck // nil, or the session is over
}

// happenLast makes an event happen that ends the session.
func (c *charger) happenLast(
	outer, ctx context.Context,
	kind chance.Kind,
) error {
	if kind == chance.Reboot {
		outer, cancel := context.WithTimeout(outer, bootLimit)
		defer cancel()

		err := c.bay.rebootAfter(outer, c.endSession)
		if err != nil {
			// The session has ended, so its error does not say this.
			c.note("reboot failed: " + err.Error())
		}

		return err
	}

	leave := c.bay.Unplug
	if kind == chance.CarFault {
		leave = func(int) error {
			return c.inTurn(ctx, c.bay.CarFault, faultTime, c.bay.Unplug)
		}
	}

	err := leave(onlyEVSE)
	if err == nil {
		c.endSession()
	}

	return err
}

// inTurn does one action, waits, and does the next.
func (c *charger) inTurn(
	ctx context.Context,
	first func(evse int) error,
	wait time.Duration,
	next func(evse int) error,
) error {
	err := first(onlyEVSE)
	if err != nil {
		return err
	}

	err = c.fleet.clock.Wait(ctx, wait)
	if err != nil {
		return err //nolint:wrapcheck // the session is over
	}

	return next(onlyEVSE)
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
