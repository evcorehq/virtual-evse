// SPDX-License-Identifier: MIT

package station

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// errExited means that EVerest ended before it was ready.
var errExited = errors.New("station: EVerest ended")

// restartLimit bounds the boot after EVerest ended by itself.
const restartLimit = 5 * time.Minute

// restart is a boot that nobody called for: EVerest ended by itself.
type restart struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// cut ends the restart early.
func (r *restart) cut() { r.cancel() }

// awaitExit restarts the station when EVerest ends by itself, as after a
// Reset from the CSMS. On a real station the service manager does that. OCPP
// wants it: 1.6 section 5.14, and B11.FR.03 and B11.FR.04 of 2.0.1 and 2.1
// Part 2. running ends when the station is stopped or rebooted.
func (s *Station) awaitExit(running context.Context, exited <-chan struct{}) {
	select {
	case <-running.Done():
		return
	case <-exited:
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(running),
		restartLimit)
	defer cancel()

	s.mu.Lock()
	if running.Err() != nil { // a stop or a reboot was faster
		s.mu.Unlock()

		return
	}

	current := &restart{cancel: cancel, done: make(chan struct{})}
	defer close(current.done)

	s.starting = true
	s.restart = current
	err := s.halt(ctx)
	s.mu.Unlock()

	if err == nil {
		err = s.boot(ctx)
	}

	_ = s.finishStart(err) // the station is stopped then, as callers see

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.restart == current { // EVerest can have ended again by now
		s.restart = nil
		// A client can have started it by now.
		s.hasEnded.Store(err != nil && s.bus == nil && !s.starting)
	}
}

// lockIdle locks mu while no restart runs. It does act to each restart that
// runs, and waits for its end. It reports whether there was one. With an error
// mu is not locked.
func (s *Station) lockIdle(
	ctx context.Context, act func(*restart),
) (bool, error) {
	wasRestarting := false

	for {
		s.mu.Lock()

		current := s.restart
		if current == nil {
			return wasRestarting, nil
		}

		s.mu.Unlock()

		wasRestarting = true

		act(current)

		select {
		case <-current.done:
		case <-ctx.Done():
			return true, fmt.Errorf(wrapStation, ctx.Err())
		}
	}
}
