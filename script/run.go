// SPDX-License-Identifier: MIT

package script

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/fault"
	"github.com/evcorehq/virtual-evse/pace"
	"github.com/evcorehq/virtual-evse/station"
)

var (
	// ErrNoCard is the error of [Run] for a "token" step without an ID
	// when the station has no card of its own.
	ErrNoCard = errors.New("the token step needs a card ID")
	// ErrNoEvent is the error that [Run] wraps when a "wait-for" event did
	// not come in time.
	ErrNoEvent = errors.New("the event did not come")
	// ErrEventsEnded is the error that [Run] wraps when a "wait-for" event
	// cannot come any more, for example because the station stopped.
	ErrEventsEnded = errors.New("the station sends no events any more")
)

// bootWait bounds a reboot.
const bootWait = 2 * time.Minute

const one = 1

// Station is what a script drives. [station.Station] and
// container.Station implement it.
//
//nolint:interfacebloat // one method per action
type Station interface {
	PlugIn(evse int) error
	Unplug(evse int) error
	SetDemand(evse int, demand carsim.Demand) error
	Pause(evse int) error
	Resume(evse int) error
	CarFault(evse int) error
	RaiseFault(evse int, kind fault.Fault) error
	ClearFault(evse int, kind fault.Fault) error
	NetworkDown() error
	DegradeNetwork(network station.Network) error
	NetworkUp() error
	PresentToken(evse int, token station.Token) error
	Reboot(ctx context.Context) error
	Events(ctx context.Context) (<-chan station.Event, error)
}

// Config says where and how a script runs.
type Config struct {
	// Station is the running station.
	Station Station
	// EVSE is the EVSE of every action, from 1.
	EVSE int
	// Card is the station's own card, for "token" without an ID.
	Card string
	// Clock runs the "wait" steps.
	Clock *pace.Clock
	// Before is called before each step.
	Before func(Step)
}

// Run runs the steps in order and stops at the first that fails. Its error
// names the line, if the step has one. It starts no step after ctx has ended.
//
// A "wait-for" step looks at the events of this run in order. It takes the
// first one with its name that came after the event of the "wait-for"
// before it. So an event that came during another step is not missed.
func (s Script) Run(ctx context.Context, cfg Config) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	run := runner{
		Config: cfg,
		inbox: inbox{
			mu: sync.Mutex{}, events: nil, more: make(chan struct{}, one),
			ended: nil,
		},
	}

	err := run.listen(ctx)
	if err != nil {
		return err
	}

	for _, step := range s {
		err = run.do(ctx, step)
		if err != nil {
			return step.failed(err)
		}
	}

	return nil
}

// failed names the step and its line. A step of [ParseStep] has no line.
func (s Step) failed(err error) error {
	if s.Line == none {
		return fmt.Errorf("%s: %w", s, err)
	}

	return fmt.Errorf("line %d: %s: %w", s.Line, s, err)
}

type runner struct {
	Config

	inbox inbox
}

// listen collects the events of the station until its stream ends.
func (r *runner) listen(ctx context.Context) error {
	events, err := r.Station.Events(ctx)
	if err != nil {
		return fmt.Errorf("events: %w", err)
	}

	ended := make(chan struct{})
	r.inbox.ended = ended

	go func() {
		defer close(ended)

		for event := range events {
			if event.EVSE == r.EVSE {
				r.inbox.add(event.Name)
			}
		}
	}()

	return nil
}

//nolint:exhaustive,wrapcheck // act does the other actions, Run wraps
func (r *runner) do(ctx context.Context, step Step) error {
	r.Before(step)

	// The run can end while Before tells about the step.
	if ctx.Err() != nil {
		return ctx.Err()
	}

	switch step.Action {
	case Wait:
		return r.Clock.Wait(ctx, step.Duration)
	case WaitFor:
		return r.inbox.await(ctx, step.Event, step.Duration)
	case Reboot:
		return r.reboot(ctx)
	default:
		return r.act(step)
	}
}

// act does one action of the driver or of the car.
//
//nolint:exhaustive,wrapcheck // do does the other actions, Run wraps
func (r *runner) act(step Step) error {
	switch step.Action {
	case PlugIn:
		return r.Station.PlugIn(r.EVSE)
	case Unplug:
		return r.Station.Unplug(r.EVSE)
	case Demand:
		return r.Station.SetDemand(r.EVSE, step.Demand)
	case Pause:
		return r.Station.Pause(r.EVSE)
	case Resume:
		return r.Station.Resume(r.EVSE)
	case CarFault:
		return r.Station.CarFault(r.EVSE)
	case Token:
		return r.present(step.Token, step.TokenType)
	default:
		return r.disturb(step)
	}
}

// disturb changes the hardware or the network of the station.
//
//nolint:exhaustive,wrapcheck // act does the other actions, Run wraps
func (r *runner) disturb(step Step) error {
	switch step.Action {
	case Fault:
		return r.Station.RaiseFault(r.EVSE, step.Fault)
	case ClearFault:
		return r.Station.ClearFault(r.EVSE, step.Fault)
	case NetworkDown:
		return r.Station.NetworkDown()
	case NetworkUp:
		return r.Station.NetworkUp()
	case NetworkDegrade:
		return r.Station.DegradeNetwork(step.Network)
	default:
		return fmt.Errorf("%w: unknown action %q", ErrInvalid, step.Action)
	}
}

func (r *runner) present(uid, kind string) error {
	if uid == "" {
		uid = r.Card
	}

	if uid == "" {
		return ErrNoCard
	}

	//nolint:wrapcheck // Run names the step
	return r.Station.PresentToken(r.EVSE, tokenOf(uid, kind))
}

// reboot reboots the station and listens again, since a reboot ends the
// event stream.
func (r *runner) reboot(ctx context.Context) error {
	bootCtx, cancel := context.WithTimeout(ctx, bootWait)
	defer cancel()

	err := r.Station.Reboot(bootCtx)
	if err != nil {
		return err //nolint:wrapcheck // Run names the step
	}

	return r.listen(ctx)
}

// inbox keeps the events that no "wait-for" has looked at.
type inbox struct {
	mu     sync.Mutex
	events []station.EventName
	more   chan struct{} // holds one value after an add

	// ended closes after the last event of the stream. Only the goroutine
	// of Run uses the field: a reboot gives a new stream.
	ended <-chan struct{}
}

func (i *inbox) add(name station.EventName) {
	i.mu.Lock()
	i.events = append(i.events, name)
	i.mu.Unlock()

	select {
	case i.more <- struct{}{}:
	default:
	}
}

// take removes the events up to the first with this name. It returns false
// when there is none, and then no event is left.
func (i *inbox) take(name station.EventName) bool {
	i.mu.Lock()
	defer i.mu.Unlock()

	for index, event := range i.events {
		if event == name {
			i.events = i.events[index+one:]

			return true
		}
	}

	i.events = nil

	return false
}

func (i *inbox) await(
	ctx context.Context,
	name station.EventName,
	limit time.Duration,
) error {
	timer := time.NewTimer(limit)
	defer timer.Stop()

	for !i.take(name) {
		select {
		case <-ctx.Done():
			return ctx.Err() //nolint:wrapcheck // Run names the step
		case <-timer.C:
			return ErrNoEvent
		case <-i.more:
		case <-i.ended:
			return i.last(ctx, name)
		}
	}

	return nil
}

// last looks for an event after the end of the stream, which ends with ctx
// too.
func (i *inbox) last(ctx context.Context, name station.EventName) error {
	switch {
	case i.take(name):
		return nil
	case ctx.Err() != nil:
		return ctx.Err() //nolint:wrapcheck // Run names the step
	default:
		return ErrEventsEnded
	}
}
