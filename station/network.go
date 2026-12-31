// SPDX-License-Identifier: MIT

package station

import (
	"context"
	"fmt"

	"github.com/evcorehq/virtual-evse/internal/relay"
)

// NetworkDown cuts the connection to the CSMS and refuses new ones until
// [Station.NetworkUp]. The station goes on, also through a reboot: it keeps
// the messages of a transaction and tries to connect again. The station
// needs [Config] Relay.
func (s *Station) NetworkDown() error {
	return s.withRelay((*relay.Relay).Down)
}

// NetworkUp brings the connection back. The station connects at its next
// try, which its OCPP settings time.
func (s *Station) NetworkUp() error {
	return s.withRelay((*relay.Relay).Up)
}

func (s *Station) withRelay(change func(*relay.Relay)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch {
	case !s.cfg.Relay:
		return ErrNoRelay
	case s.relay == nil:
		return ErrNotRunning
	default:
		change(s.relay)

		return nil
	}
}

// openRelay starts the relay, if the station has one.
func (s *Station) openRelay(ctx context.Context) error {
	if !s.cfg.Relay {
		return nil
	}

	opened, err := relay.Start(ctx)
	if err != nil {
		return fmt.Errorf(wrapStation, err)
	}

	s.mu.Lock()
	s.relay = opened
	s.mu.Unlock()

	return nil
}

// closeRelay ends the relay. The caller holds mu.
func (s *Station) closeRelay() {
	if s.relay != nil {
		s.relay.Close()
		s.relay = nil
	}
}

// environment returns what EVerest finds in its environment: the relay, if
// the station has one.
func (s *Station) environment() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.relay == nil {
		return nil
	}

	return s.relay.Env()
}
