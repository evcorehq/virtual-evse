// SPDX-License-Identifier: MIT

package station

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/evcorehq/virtual-evse/internal/relay"
	"github.com/evcorehq/virtual-evse/profile"
)

// relayFile keeps the address of the relay, in the station folder.
const relayFile = "relay-address"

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

	opened, err := relay.Start(ctx, s.cfg.Profile.CSMSURL,
		filepath.Join(s.cfg.Dir, relayFile))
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

// profileInside returns the profile as EVerest gets it: with the relay as
// its CSMS.
func (s *Station) profileInside() profile.Profile {
	s.mu.Lock()
	defer s.mu.Unlock()

	inside := s.cfg.Profile
	if s.relay != nil {
		inside.CSMSURL = s.relay.URL()
	}

	return inside
}
