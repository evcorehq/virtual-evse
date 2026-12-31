// SPDX-License-Identifier: MIT

package fleet

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/evcorehq/virtual-evse/machine"
	"github.com/evcorehq/virtual-evse/pace"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/script"
	"github.com/evcorehq/virtual-evse/station"
)

var (
	// ErrNoStation is the error that [Fleet.Do] wraps when the fleet has
	// no station with that identity.
	ErrNoStation = errors.New("the fleet has no such station")
	// ErrNotUp is the error that [Fleet.Do] wraps when the station has not
	// started yet, or has failed.
	ErrNotUp = errors.New("the station is not up")
	// ErrInvalidAction is the error that [Fleet.Do] wraps for an action
	// that only a script can do.
	ErrInvalidAction = errors.New("a wait works only in a script")
)

// startTogether is how many stations start at the same time.
const startTogether = 16

// Station is what a fleet drives. station.Station and container.Station
// implement it.
type Station interface {
	script.Station

	Messages(ctx context.Context) (<-chan station.Message, error)
}

// Config is what a fleet needs.
type Config struct {
	Plan Plan
	// Launch builds a station and starts it. The caller stops
	// it, after [Fleet.Run] has returned.
	Launch func(ctx context.Context, prof profile.Profile) (Station, error)
	// Operator enrols the stations. Plan.Enrolment needs it.
	Operator Operator
	// Machine returns the load of the machine that runs the stations, and
	// Stop stops a station when that machine stays too busy. Without
	// Machine the fleet has no guard.
	Machine func(ctx context.Context) (machine.Load, error)
	Stop    func(ctx context.Context, stationID string)
}

// Fleet is a group of stations. Its methods are safe for concurrent use.
type Fleet struct {
	plan     Plan
	clock    *pace.Clock
	chargers []*charger
	records  *records
	guard    *guard

	mu       sync.Mutex
	started  time.Time
	finished bool
}

// New checks the plan and returns a fleet that has not started. Its error
// wraps [ErrInvalidPlan].
func New(cfg Config) (*Fleet, error) {
	err := cfg.Plan.Validate()
	if err != nil {
		return nil, err
	}

	if cfg.Plan.Enrolment != nil && cfg.Operator == nil {
		return nil, invalid("an enrolment needs an operator")
	}

	clock, err := pace.New(cfg.Plan.Speed)
	if err != nil {
		return nil, fmt.Errorf(wrapPlan, ErrInvalidPlan, err)
	}

	fleet := &Fleet{
		plan: cfg.Plan, clock: clock, chargers: nil,
		records: &records{
			mu: sync.Mutex{}, answers: map[answersKey]Answers{},
			cars: map[string]CarStatus{}, log: nil,
		},
		guard: nil,
		mu:    sync.Mutex{}, started: time.Time{}, finished: false,
	}
	fleet.guard = newGuard(fleet, cfg)

	for index, identity := range cfg.Plan.Identities() {
		fleet.chargers = append(fleet.chargers,
			newCharger(index+one, identity, fleet, cfg))
	}

	return fleet, nil
}

// Run starts the stations and runs their sessions. It returns when every
// station is done, has failed or was stopped by the guard, or when ctx ends.
// The other stations stay up. Call it once.
func (f *Fleet) Run(ctx context.Context) {
	f.mu.Lock()
	f.started = time.Now()
	f.mu.Unlock()

	turns := make(chan struct{}, startTogether)
	guardCtx, stopGuard := context.WithCancel(ctx)

	var guarding sync.WaitGroup

	guarding.Go(func() { f.guard.watch(guardCtx) })

	var running sync.WaitGroup

	for index, member := range f.chargers {
		delay := f.plan.Ramp * time.Duration(index) /
			time.Duration(f.plan.Count)

		running.Go(func() { member.run(ctx, delay, turns) })
	}

	running.Wait()
	stopGuard()
	guarding.Wait()

	f.mu.Lock()
	f.finished = ctx.Err() == nil
	f.mu.Unlock()
}

// SetSpeed changes the speed of the waits, also of those that run. Its
// error wraps [pace.ErrInvalidSpeed].
func (f *Fleet) SetSpeed(speed int) error {
	return f.clock.SetSpeed(speed) //nolint:wrapcheck // says it all
}

// Status returns a snapshot of the fleet.
func (f *Fleet) Status() Status {
	answers, log := f.records.snapshot()

	f.mu.Lock()
	defer f.mu.Unlock()

	status := Status{
		Started:  f.started,
		Finished: f.finished,
		Speed:    f.clock.Speed(),
		Sessions: f.plan.Sessions,
		Seed:     f.plan.Seed,
		Machine:  f.guard.snapshot(),
		Stations: make([]StationStatus, len(f.chargers)),
		Answers:  answers,
		Cars:     f.records.carsOf(f.plan.Cars),
		Log:      log,
	}

	for index, member := range f.chargers {
		status.Stations[index] = member.snapshot()
	}

	return status
}

// Do does one action on the named stations at the same time, or on every
// station that is up when no identity is given. Their scripts go on. An
// action that makes no sense, such as "unplug" without a car, is skipped. A
// reboot ends the session of the station.
//
// Do tries every station and returns the first error.
func (f *Fleet) Do(
	ctx context.Context,
	step script.Step,
	stationIDs ...string,
) error {
	if step.Action == script.Wait || step.Action == script.WaitFor {
		return fmt.Errorf("%w: %s", ErrInvalidAction, step)
	}

	members, err := f.members(stationIDs)
	if err != nil {
		return err
	}

	results := make(chan error, len(members))

	for _, member := range members {
		go func() { results <- member.do(ctx, step) }()
	}

	var failures []error

	for range members {
		failures = append(failures, <-results)
	}

	return cmp.Or(failures...) //nolint:wrapcheck // the first of ours
}

// members returns the named chargers, or all that are up.
func (f *Fleet) members(stationIDs []string) ([]*charger, error) {
	byID := map[string]*charger{}

	var started []*charger

	for _, member := range f.chargers {
		byID[member.identity.StationID] = member

		if member.isUp() {
			started = append(started, member)
		}
	}

	if len(stationIDs) == none {
		return started, nil
	}

	named := make([]*charger, len(stationIDs))

	for index, stationID := range stationIDs {
		member, known := byID[stationID]
		if !known {
			return nil, fmt.Errorf("%w: %s", ErrNoStation, stationID)
		}

		named[index] = member
	}

	return named, nil
}
