// SPDX-License-Identifier: MIT

// Package pace is a clock for waits that a speed shortens, from 1x to 10x
// (ADR 0015). It scales the waits of a script only: EVerest and the CSMS
// keep real time.
//
// At speed 10, a wait of 9 minutes takes 54 seconds. The speed can change while
// a script runs, and a [Clock] can serve many stations at once.
package pace

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// The range of a speed.
const (
	MinSpeed = 1
	MaxSpeed = 10
)

// elapsed is what is left of a wait that is over.
const elapsed = 0

// ErrInvalidSpeed is the error that [New] and [Clock.SetSpeed] wrap for a
// speed outside [MinSpeed] to [MaxSpeed].
var ErrInvalidSpeed = errors.New("pace: invalid speed")

// Clock runs waits at a speed that can change while they run. Its methods
// are safe for concurrent use.
type Clock struct {
	mu      sync.Mutex
	speed   int
	changed chan struct{} // closed when the speed changes
}

// New returns a clock that runs at speed times real time.
func New(speed int) (*Clock, error) {
	err := check(speed)
	if err != nil {
		return nil, err
	}

	return &Clock{
		mu: sync.Mutex{}, speed: speed, changed: make(chan struct{}),
	}, nil
}

func check(speed int) error {
	if speed < MinSpeed || speed > MaxSpeed {
		return fmt.Errorf("%w: %d is not %d to %d", ErrInvalidSpeed, speed,
			MinSpeed, MaxSpeed)
	}

	return nil
}

// Speed returns the current speed.
func (c *Clock) Speed() int {
	speed, _ := c.now()

	return speed
}

// SetSpeed changes the speed. What is left of each running wait goes on at
// the new speed.
func (c *Clock) SetSpeed(speed int) error {
	err := check(speed)
	if err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.speed = speed
	close(c.changed)
	c.changed = make(chan struct{})

	return nil
}

// Wait waits for wait divided by the speed. It returns the error of ctx when
// ctx ends first, and nil otherwise.
func (c *Clock) Wait(ctx context.Context, wait time.Duration) error {
	left := wait

	for left > elapsed {
		speed, changed := c.now()
		began := time.Now()
		timer := time.NewTimer(left / time.Duration(speed))

		select {
		case <-ctx.Done():
			timer.Stop()

			return ctx.Err() //nolint:wrapcheck // documented
		case <-timer.C:
			return nil
		case <-changed:
			timer.Stop()

			left -= time.Since(began) * time.Duration(speed)
		}
	}

	return ctx.Err() //nolint:wrapcheck // documented
}

// now returns the speed and the channel that closes when it changes.
func (c *Clock) now() (int, <-chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.speed, c.changed
}
