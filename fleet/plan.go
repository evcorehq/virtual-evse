// SPDX-License-Identifier: MIT

package fleet

import (
	"errors"
	"fmt"
	"time"

	"github.com/evcorehq/virtual-evse/chance"
	"github.com/evcorehq/virtual-evse/pace"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/script"
)

// MaxCount is the largest number of stations in a fleet.
const MaxCount = 100

// MeterInterval is the time between two meter values when the profile of
// the plan has none.
const MeterInterval = time.Minute

// ErrInvalidPlan is the error that every wrong plan wraps.
var ErrInvalidPlan = errors.New("invalid fleet plan")

const (
	none     = 0
	one      = 1
	onlyEVSE = 1
	wrapPlan = "%w: %w"
	idFormat = "%s%03d"
	cardForm = "EC%06X"
)

// Plan says what a fleet is and does.
type Plan struct {
	// Profile is shared by every station. Its StationID is the start of
	// each identity: "cp" with 100 stations gives cp001 to cp100. A fleet
	// needs OCPP 1.6, one EVSE and security profile 0 or 1.
	Profile profile.Profile
	// Count is the number of stations, 1 to [MaxCount].
	Count int
	// Script runs once per session on each station. An empty one leaves
	// the stations idle.
	Script script.Script
	// Sessions is the number of sessions per station; 0 goes on until the
	// fleet stops.
	Sessions int
	// Ramp is the time over which the stations start.
	Ramp time.Duration
	// Speed is the speed of the waits in the script (see package pace).
	Speed int
	// Random holds the random events, nil for none. They need a script.
	Random chance.Table
	// Seed fixes the draws of the random events.
	Seed uint64
}

// Identity is what a CSMS must know to accept a station.
type Identity struct {
	// StationID is the identity of the station.
	StationID string
	// Card is the token of a "token" step without an ID.
	Card string
}

// Identities returns the identities of a fleet of count stations, whose
// station identities start with prefix.
func Identities(prefix string, count int) []Identity {
	identities := make([]Identity, count)

	for index := range identities {
		number := index + one
		identities[index] = Identity{
			StationID: fmt.Sprintf(idFormat, prefix, number),
			Card:      fmt.Sprintf(cardForm, number),
		}
	}

	return identities
}

// Validate checks the plan. Its error wraps [ErrInvalidPlan].
func (p Plan) Validate() error {
	if p.Count < one || p.Count > MaxCount {
		return invalid("%d stations, not 1 to %d", p.Count, MaxCount)
	}

	_, err := pace.New(p.Speed)
	if err != nil {
		return fmt.Errorf(wrapPlan, ErrInvalidPlan, err)
	}

	switch {
	case p.Sessions < none, p.Ramp < none:
		return invalid("the sessions and the ramp cannot be negative")
	case len(p.Random) > none && len(p.Script) == none:
		return invalid("random events need a script")
	default:
		return p.checkProfile()
	}
}

func (p Plan) checkProfile() error {
	last := Identities(p.Profile.StationID, p.Count)[p.Count-one]

	err := p.profileOf(last).Validate()
	if err != nil {
		return fmt.Errorf(wrapPlan, ErrInvalidPlan, err)
	}

	switch {
	case p.Profile.OCPPVersion != profile.OCPP16:
		return invalid("a fleet speaks OCPP 1.6, not %s",
			p.Profile.OCPPVersion)
	case p.Profile.EVSEs != onlyEVSE:
		return invalid("a fleet station has 1 EVSE, not %d", p.Profile.EVSEs)
	case p.Profile.SecurityProfile > profile.SecurityProfileBasic:
		return invalid("a fleet has security profile 0 or 1, not %d",
			p.Profile.SecurityProfile)
	default:
		return nil
	}
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidPlan, fmt.Sprintf(format, args...))
}

// profileOf returns the profile of one station.
func (p Plan) profileOf(identity Identity) profile.Profile {
	prof := p.Profile
	prof.StationID = identity.StationID

	if prof.MeterInterval == none {
		prof.MeterInterval = MeterInterval
	}

	return prof
}
