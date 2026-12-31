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
	}
}

// endRestart waits until a restart that runs has ended, after it did act to
// it. It reports whether there was one.
func (s *Station) endRestart(
	ctx context.Context, act func(*restart),
) (bool, error) {
	s.mu.Lock()
	current := s.restart
	s.mu.Unlock()

	if current == nil {
		return false, nil
	}

	act(current)

	select {
	case <-current.done:
		return true, nil
	case <-ctx.Done():
		return true, fmt.Errorf(wrapStation, ctx.Err())
	}
}
