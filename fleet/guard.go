// SPDX-License-Identifier: MIT

package fleet

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/evcorehq/virtual-evse/machine"
)

// errShed ends the part of a station that the guard stopped.
var errShed = errors.New("stopped to protect the machine")

const (
	// guardEvery is the time between two looks at the machine, and
	// guardLimit how long a look may take.
	guardEvery = 5 * time.Second
	guardLimit = 10 * time.Second
	// patience is the number of busy looks in a row before a station has
	// to stop.
	patience = 3
	gigabyte = 1 << 30
)

// guard keeps the machine usable (ADR 0016). While it is busy, no station
// starts. When it stays busy, the stations that wait never start, and then
// the others stop, one at a time, in the order of surplus.
type guard struct {
	fleet *Fleet
	look  func(ctx context.Context) (machine.Load, error)
	stop  func(ctx context.Context, stationID string)

	mu     sync.Mutex
	load   machine.Load
	strike int
	// ready is closed while stations may start.
	ready   chan struct{}
	isBlind bool
}

func newGuard(fleet *Fleet, cfg Config) *guard {
	ready := make(chan struct{})
	close(ready)

	return &guard{
		fleet: fleet, look: cfg.Machine, stop: cfg.Stop,
		mu:     sync.Mutex{},
		load:   machine.Load{CPUs: none, CPU: none, Memory: none, Free: none},
		strike: none, ready: ready, isBlind: false,
	}
}

// watch looks at the machine until ctx ends.
func (g *guard) watch(ctx context.Context) {
	if g.look == nil {
		return
	}

	for {
		g.check(ctx)

		if !pause(ctx, guardEvery) {
			return
		}
	}
}

// check looks at the machine once. When it cannot, the fleet goes on
// without a guard, and the log says so once.
func (g *guard) check(ctx context.Context) {
	lookCtx, cancel := context.WithTimeout(ctx, guardLimit)
	defer cancel()

	load, err := g.look(lookCtx)
	if err != nil {
		if ctx.Err() == nil && !g.isBlind {
			g.isBlind = true
			g.fleet.records.note("", "no guard: "+err.Error())
		}

		load = machine.Load{CPUs: none, CPU: none, Memory: none, Free: none}
	}

	g.set(load)

	if g.mustShed(load) {
		g.shed(ctx, load)
	}
}

// set records the load and opens or closes the gate for new stations.
func (g *guard) set(load machine.Load) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.load = load

	select {
	case <-g.ready:
		if load.IsBusy() {
			g.ready = make(chan struct{})
		}
	default:
		if !load.IsBusy() {
			close(g.ready)
		}
	}
}

// admit waits until a station may start. It returns false when ctx ended.
func (g *guard) admit(ctx context.Context) bool {
	g.mu.Lock()
	ready := g.ready
	g.mu.Unlock()

	select {
	case <-ready:
		return ctx.Err() == nil
	case <-ctx.Done():
		return false
	}
}

// mustShed reports whether a station has to stop. A start keeps the CPU
// busy for a while, so that alone is no reason.
func (g *guard) mustShed(load machine.Load) bool {
	switch {
	case load.IsCritical():
		return true
	case !load.IsBusy(), g.fleet.isStarting():
		g.strike = none

		return false
	default:
		g.strike++

		return g.strike >= patience
	}
}

// shed gives up the stations that wait, or stops one that runs.
func (g *guard) shed(ctx context.Context, load machine.Load) {
	g.strike = none
	reason := fmt.Sprintf("the machine is busy: CPU at %d%%, %.1f GB free",
		load.Percent(), float64(load.Free)/gigabyte)

	waiting, next := g.fleet.surplus()
	for _, one := range waiting {
		one.shed("not started, " + reason)
	}

	if len(waiting) > none || next == nil {
		return
	}

	next.shed("stopped, " + reason)
	g.stop(ctx, next.identity.StationID)
}

func (g *guard) snapshot() machine.Load {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.load
}

// isStarting reports whether a station boots.
func (f *Fleet) isStarting() bool {
	for _, member := range f.chargers {
		if member.snapshot().State == Starting {
			return true
		}
	}

	return false
}

// surplus returns the stations that have not started, and the one to stop
// next: a station that has failed, then one that is done, or else the newest
// one (ADR 0021). The last station that works never stops.
func (f *Fleet) surplus() ([]*charger, *charger) {
	var waiting, working, done, failed []*charger

	for _, member := range f.chargers {
		switch now := member.snapshot(); {
		case now.State == Waiting:
			waiting = append(waiting, member)
		case member.isLeftOver():
			failed = append(failed, member)
		case !member.isUp():
		case now.State == Done:
			done = append(done, member)
		default:
			working = append(working, member)
		}
	}

	if len(working) == one {
		working = nil
	}

	for _, members := range [][]*charger{failed, done, working} {
		if len(members) > none {
			return waiting, members[len(members)-one]
		}
	}

	return waiting, nil
}
