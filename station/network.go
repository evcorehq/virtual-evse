// SPDX-License-Identifier: MIT

package station

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/evcorehq/virtual-evse/internal/relay"
)

// NetworkDown cuts the connection to the CSMS and refuses new ones until
// [Station.NetworkUp]. The station goes on, also through a reboot: it keeps
// the messages of a transaction and tries to connect again. The station
// needs [Config] Relay.
func (s *Station) NetworkDown() error {
	return s.withRelay((*relay.Relay).Down)
}

// ErrInvalidNetwork is the error that [Network.Validate] wraps.
var ErrInvalidNetwork = errors.New("invalid network")

// Network describes a bad network. Its problems can come together.
type Network struct {
	// Delay is the time that each piece of data needs, in each direction.
	Delay time.Duration
	// BytesPerSecond limits each direction. 0 means no limit.
	BytesPerSecond int
	// BreakEvery breaks the connection again and again, on average after
	// this time. The station can connect again at once. 0 means never.
	BreakEvery time.Duration
	// IsSilent lets no data through and breaks nothing: each side only sees
	// that the other one does not answer.
	IsSilent bool
}

// Validate checks that the network has a problem, no value below 0, and no
// rate above 2147483647, the most that the API can carry. It returns an error
// that wraps [ErrInvalidNetwork], or nil.
func (n Network) Validate() error {
	const none = 0

	switch {
	case n.Delay < none, n.BytesPerSecond < none, n.BreakEvery < none:
		return fmt.Errorf("%w: a value is below 0", ErrInvalidNetwork)
	case n.BytesPerSecond > math.MaxInt32:
		return fmt.Errorf("%w: the rate is above %d", ErrInvalidNetwork,
			math.MaxInt32)
	case n.isGood():
		return fmt.Errorf("%w: it has no problem", ErrInvalidNetwork)
	default:
		return nil
	}
}

func (n Network) isGood() bool {
	const none = 0

	return n.Delay == none && n.BytesPerSecond == none &&
		n.BreakEvery == none && !n.IsSilent
}

// DegradeNetwork makes the connection to the CSMS bad, in place of what it was
// before, until [Station.NetworkUp] or [Station.NetworkDown]. The station needs
// [Config] Relay.
func (s *Station) DegradeNetwork(network Network) error {
	err := network.Validate()
	if err != nil {
		return err
	}

	return s.withRelay(func(open *relay.Relay) {
		open.Degrade(relay.Conditions(network))
	})
}

// NetworkState is the network of a station now. The zero value is a good one.
type NetworkState struct {
	Network

	// IsDown tells that the connection is cut.
	IsDown bool
}

// NetworkState returns how the network is. A reboot does not change it.
func (s *Station) NetworkState() (NetworkState, error) {
	var state NetworkState

	err := s.withRelay(func(open *relay.Relay) {
		now, isDown := open.State()
		state = NetworkState{Network: Network(now), IsDown: isDown}
	})

	return state, err
}

// NetworkUp brings a good connection back. The station connects at its next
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
