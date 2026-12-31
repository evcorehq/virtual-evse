// SPDX-License-Identifier: MIT

package station

import (
	"context"
	"time"
)

// restartLimit bounds a restart that nobody waits for. A station boots in
// some seconds, and longer when many boot at once.
const restartLimit = 5 * time.Minute

// restart is a restart of the station that nobody called for. One that
// failed stays until the next Stop or Start, because no caller has its error.
type restart struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// watch boots the station again when EVerest ends by itself. EVerest does so
// after a Reset from the CSMS, and leaves the boot to whoever runs it
// (docs/upstream.md). It does so after a crash too, like the watchdog of a
// real station. ctx ends when something else stops the station.
func (s *Station) watch(ctx context.Context, exited <-chan struct{}) {
	select {
	case <-ctx.Done():
		return
	case <-exited:
	}

	bootCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx),
		restartLimit)
	defer cancel()

	s.mu.Lock()

	if ctx.Err() != nil { // it was stopped just now
		s.mu.Unlock()

		return
	}

	own := &restart{cancel: cancel, done: make(chan struct{})}
	s.restart = own

	// A restart that fails leaves a station that does not run, as Reboot
	// does. The log of EVerest has the reason.
	err := s.cycle(bootCtx)

	s.mu.Lock()
	if err == nil && s.restart == own { // it can have another one by now
		s.restart = nil
	}
	s.mu.Unlock()

	close(own.done)
}

// endRestart ends the restart that runs, if any, and waits for its end. It
// reports whether there was one, also when it has failed before.
func (s *Station) endRestart() bool {
	s.mu.Lock()
	running := s.restart
	s.mu.Unlock()

	if running == nil {
		return false
	}

	running.cancel()
	<-running.done

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.restart == running {
		s.restart = nil
	}

	return true
}
