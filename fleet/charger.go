// SPDX-License-Identifier: MIT

package fleet

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/evcorehq/virtual-evse/chance"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/script"
)

var (
	errNotBooted = errors.New("the CSMS did not accept BootNotification")
	errStopped   = errors.New("the station stopped")
	// errEnded ends the script of a session early, on purpose.
	errEnded = errors.New("an event ended the session")
)

const (
	// bootLimit bounds the wait for the accepted BootNotification.
	bootLimit = 2 * time.Minute
	// settleLimit is how long the messages of a session may be missing
	// after its script.
	settleLimit = time.Minute
	// pauseAfterFailure keeps a station whose script fails at once from
	// spinning.
	pauseAfterFailure = 5 * time.Second
)

// charger is one station of a fleet and its driver.
type charger struct {
	number   int // from 1
	identity Identity
	profile  profile.Profile
	plan     Plan
	fleet    *Fleet
	launch   func(context.Context, profile.Profile) (Station, error)
	operator Operator // nil without an enrolment
	ledger   *ledger
	car      Car // of the session; only the driver uses it

	mu     sync.Mutex
	status StationStatus
	bay    *bay                    // nil while the station is not up
	end    context.CancelCauseFunc // ends the script; nil without one
	leave  context.CancelFunc      // ends the part in the fleet
	left   bool                    // the guard stopped the station
	// launched says that the station runs, also after it has failed.
	launched bool
}

func newCharger(
	number int,
	identity Identity,
	fleet *Fleet,
	cfg Config,
) *charger {
	return &charger{
		number:   number,
		identity: identity,
		profile:  fleet.plan.ProfileOf(identity),
		plan:     fleet.plan,
		fleet:    fleet,
		launch:   cfg.Launch,
		operator: cfg.Operator,
		ledger:   newLedger(fleet.records, identity.OCPPVersion),
		car:      Car{Name: "", Share: none, Script: nil},
		mu:       sync.Mutex{},
		status: StationStatus{
			Identity: identity, State: Waiting, Step: "", Session: none,
			Car: "", Completed: none, Failed: none, Ended: none, Error: "",
		},
		bay:   nil,
		end:   nil,
		leave: nil, left: false, launched: false,
	}
}

// run starts the station after the delay and runs its sessions.
func (c *charger) run(
	ctx context.Context,
	delay time.Duration,
	turns chan struct{},
) {
	// Nobody ends this context when the station is done: actions by hand go
	// on until the fleet ends.
	ctx, leave := context.WithCancel(ctx)

	c.mu.Lock()
	c.leave = leave
	hasLeft := c.left
	c.mu.Unlock()

	if hasLeft || !pause(ctx, delay) {
		return
	}

	turns <- struct{}{}

	// The guard has the last word after the wait for a turn, which can be
	// long.
	if !c.fleet.guard.admit(ctx) {
		<-turns

		return
	}

	c.update(func(s *StationStatus) { s.State = Starting })
	running, err := c.start(ctx)

	<-turns

	if err == nil {
		err = c.enrol(running)
	}

	if err == nil {
		err = c.sessions(running)
	}

	// Only the fleet and the guard end ctx, and that is no failure.
	if err != nil && ctx.Err() == nil {
		c.fail(err)
	}
}

// shed ends the station's part in the fleet. A station that is done or has
// failed keeps its state.
func (c *charger) shed(reason string) {
	c.mu.Lock()
	c.left = true

	if c.status.State != Done && c.status.State != Failed {
		c.status.State, c.status.Step = Stopped, ""
		c.status.Error = reason
	}

	leave := c.leave
	c.mu.Unlock()

	c.note(reason)

	if leave != nil {
		leave()
	}
}

// start starts the station. The context it returns ends with errStopped
// when the station stops.
func (c *charger) start(ctx context.Context) (context.Context, error) {
	prof, err := c.plan.WithCertificate(c.profile)
	if err != nil {
		return ctx, err
	}

	prof, err = c.register(ctx, prof)
	if err != nil {
		return ctx, err
	}

	vevse, err := c.launch(ctx, prof)
	if err != nil {
		return ctx, err
	}

	c.mu.Lock()
	c.launched = true
	c.mu.Unlock()

	messages, err := vevse.Messages(ctx)
	if err != nil {
		return ctx, err //nolint:wrapcheck // the status shows it as is
	}

	ctx, cancel := context.WithCancelCause(ctx)

	go func() {
		c.ledger.follow(messages)

		c.mu.Lock()
		c.launched = false
		c.mu.Unlock()

		cancel(errStopped)
	}()

	c.mu.Lock()
	c.bay = &bay{
		station: vevse, skipped: c.skipped, power: sync.RWMutex{},
		mu: sync.Mutex{}, plugged: false,
	}
	c.mu.Unlock()

	bootCtx, stop := context.WithTimeout(ctx, bootLimit)
	defer stop()

	err = c.ledger.awaitBoot(bootCtx)
	if err != nil {
		//nolint:wrapcheck // the reason is ours
		return ctx, cmp.Or(context.Cause(ctx), err)
	}

	return ctx, nil
}

// sessions runs the sessions of the plan. Without a script the station
// stays idle until ctx ends.
func (c *charger) sessions(ctx context.Context) error {
	if c.plan.isIdle() {
		c.update(func(s *StationStatus) { s.State = Idle })
		<-ctx.Done()

		return context.Cause(ctx) //nolint:wrapcheck // the reason
	}

	for number := one; c.goesOn(ctx, number); number++ {
		err := c.session(ctx, number)
		if err != nil {
			pause(ctx, pauseAfterFailure)
		}
	}

	if ctx.Err() != nil {
		return context.Cause(ctx) //nolint:wrapcheck // the reason
	}

	c.update(func(s *StationStatus) { s.State, s.Step = Done, "" })

	return nil
}

// goesOn reports whether the session with this number runs.
func (c *charger) goesOn(ctx context.Context, number int) bool {
	return ctx.Err() == nil &&
		(c.plan.Sessions == none || number <= c.plan.Sessions)
}

// session runs the script of its car once and waits for its messages.
func (c *charger) session(ctx context.Context, number int) error {
	c.car = c.plan.carOf(c.number, number)
	c.update(func(s *StationStatus) {
		s.State, s.Session, s.Car = Charging, number, c.car.Name
	})
	c.ledger.begin()

	err := c.bringCar()
	if err == nil {
		err = c.play(ctx, c.plan.Random.Draw(c.plan.Seed, c.number, number))
	}

	ended := errors.Is(err, errEnded)

	switch {
	case ended:
		err = c.finish(ctx, none)
	case err != nil:
		_ = c.bay.clear() // the script error is reported
	default:
		err = c.finish(ctx, one)
	}

	if ctx.Err() == nil {
		c.count(ended, err)
	}

	return err
}

// bringCar gives the next car its demand, so that it does not have the one
// of the car before.
func (c *charger) bringCar() error {
	if len(c.plan.Cars) == none || c.plan.Profile.IsDC() {
		return nil
	}

	return c.bay.SetDemand(onlyEVSE, c.plan.Demand)
}

// play runs the script and the random events. Its error is errEnded when an
// event ended the script.
func (c *charger) play(outer context.Context, events []chance.Event) error {
	ctx, end := context.WithCancelCause(outer)
	defer end(nil)

	c.mu.Lock()
	c.end = end
	c.mu.Unlock()

	disturbing := c.disturb(outer, ctx, events)

	err := c.car.Script.Run(ctx, script.Config{
		Station: c.reader(ctx, events), EVSE: onlyEVSE, Card: c.identity.Card,
		Clock: c.fleet.clock,
		Before: func(step script.Step) {
			c.update(func(s *StationStatus) { s.Step = step.String() })
		},
	})

	c.mu.Lock()
	c.end = nil
	c.mu.Unlock()

	reason := context.Cause(ctx)

	end(nil)
	disturbing.Wait() // a reboot goes on to its end

	return cmp.Or(reason, err) //nolint:wrapcheck // it names the line
}

// finish waits for the messages of the session. Without them it unplugs the
// car, which may still be there.
func (c *charger) finish(ctx context.Context, least int) error {
	if least == none {
		_ = c.bay.clear() // settle reports what is missing
	}

	err := c.ledger.settle(ctx, least, settleLimit)
	if err != nil {
		_ = c.bay.clear() // the missing message is reported
	}

	return err
}

func (c *charger) count(ended bool, err error) {
	if err != nil && c.car.Name != "" {
		err = fmt.Errorf("%s: %w", c.car.Name, err)
	}

	c.update(func(status *StationStatus) {
		result := CarStatus{
			Name: c.car.Name, Completed: none, Failed: none, Ended: none,
		}

		switch {
		case err != nil:
			result.Failed = one
			status.Error = err.Error()
		case ended:
			result.Ended = one
		default:
			result.Completed = one
		}

		status.Completed += result.Completed
		status.Failed += result.Failed
		status.Ended += result.Ended
		c.fleet.records.charged(result)
	})

	if err != nil {
		c.note("session failed: " + err.Error())
	}
}

// do does an action by hand.
func (c *charger) do(ctx context.Context, step script.Step) error {
	where, isUp := c.running()
	if !isUp {
		return fmt.Errorf("%w: %s", ErrNotUp, c.identity.StationID)
	}

	c.note("by hand: " + step.String())

	if step.Action == script.Reboot {
		ctx, cancel := context.WithTimeout(ctx, bootLimit)
		defer cancel()

		return where.rebootAfter(ctx, c.endSession)
	}

	return script.Script{step}.Run( //nolint:wrapcheck // names the action
		ctx, script.Config{
			Station: where, EVSE: onlyEVSE, Card: c.identity.Card,
			Clock: c.fleet.clock, Before: func(script.Step) {},
		})
}

// endSession ends the script of the session, if one runs.
func (c *charger) endSession() {
	c.endWith(errEnded)
}

func (c *charger) endWith(reason error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.end != nil {
		c.end(reason)
	}
}

// fail ends the station's part in the fleet.
func (c *charger) fail(err error) {
	c.mu.Lock()
	c.bay = nil
	c.status.State = Failed
	c.status.Step = ""
	c.status.Error = err.Error()
	c.mu.Unlock()

	c.note("station failed: " + err.Error())
}

func (c *charger) skipped(action script.Action) {
	c.note("skipped: " + string(action))
}

func (c *charger) note(text string) {
	c.fleet.records.note(c.identity.StationID, text)
}

func (c *charger) update(change func(*StationStatus)) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.left { // the guard had the last word
		change(&c.status)
	}
}

func (c *charger) snapshot() StationStatus {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.status
}

// running returns the bay of the station, and whether the station is up.
func (c *charger) running() (*bay, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.bay, c.bay != nil && !c.left
}

func (c *charger) isUp() bool {
	_, isUp := c.running()

	return isUp
}

// isLeftOver reports whether the station has failed but still runs.
func (c *charger) isLeftOver() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.status.State == Failed && c.launched && !c.left
}

// pause waits in real time. It returns false when ctx ended.
func pause(ctx context.Context, wait time.Duration) bool {
	timer := time.NewTimer(wait)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
