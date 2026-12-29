// SPDX-License-Identifier: MIT

package fleet

import (
	"errors"
	"fmt"
	"slices"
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
	// needs one EVSE and security profile 0 or 1.
	Profile profile.Profile
	// Versions are the OCPP versions of the fleet (ADR 0017). The stations
	// take them in sequence, and start again after the last one. A version
	// that is there twice gets twice the stations. Without Versions every
	// station speaks the version of the profile.
	Versions []profile.Version
	// RandomVersions gives each station one of Versions at random instead,
	// so a small fleet can miss one.
	RandomVersions bool
	// CSMSURLs gives the stations of a version a CSMS address of their
	// own, in place of the one of the profile. Each version must be one of
	// the fleet.
	CSMSURLs map[profile.Version]string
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
	// Seed fixes the draws of the random versions and events.
	Seed uint64
}

// Identity is what a CSMS must know to accept a station.
type Identity struct {
	// StationID is the identity of the station.
	StationID string
	// OCPPVersion is the version that the station speaks.
	OCPPVersion profile.Version
	// Card is the token of a "token" step without an ID.
	Card string
}

// Identities returns the identity of every station, in order. It needs only
// the profile, the count, the versions and the seed of the plan. The same
// seed gives the same versions.
func (p Plan) Identities() []Identity {
	identities := make([]Identity, p.Count)

	for index := range identities {
		number := index + one
		identities[index] = Identity{
			StationID: fmt.Sprintf(idFormat, p.Profile.StationID,
				number),
			OCPPVersion: p.versionOf(number),
			Card:        fmt.Sprintf(cardForm, number),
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
	case p.RandomVersions && len(p.Versions) == none:
		return invalid("random versions need a list of versions")
	default:
		return p.checkProfile()
	}
}

// versionOf returns the version of a station by its number, from 1.
func (p Plan) versionOf(number int) profile.Version {
	switch {
	case len(p.Versions) == none:
		return p.Profile.OCPPVersion
	case p.RandomVersions:
		return p.Versions[chance.Pick(p.Seed, number, len(p.Versions))]
	default:
		return p.Versions[(number-one)%len(p.Versions)]
	}
}

// checkAddresses refuses an address that no station would use.
func (p Plan) checkAddresses() error {
	for version := range p.CSMSURLs {
		if !p.speaks(version) {
			return invalid("a CSMS address for OCPP %s, which no station "+
				"speaks", version)
		}
	}

	return nil
}

// speaks says whether version is one of the fleet.
func (p Plan) speaks(version profile.Version) bool {
	if len(p.Versions) == none {
		return version == p.Profile.OCPPVersion
	}

	return slices.Contains(p.Versions, version)
}

func (p Plan) checkProfile() error {
	err := p.checkAddresses()
	if err != nil {
		return err
	}

	last := p.Identities()[p.Count-one] // it has the longest identity

	err = p.profileOf(last).Validate()
	if err != nil {
		return fmt.Errorf(wrapPlan, ErrInvalidPlan, err)
	}

	// A version is wrong also when no station has it.
	for _, version := range p.Versions {
		last.OCPPVersion = version

		err = p.profileOf(last).Validate()
		if err != nil {
			return fmt.Errorf(wrapPlan, ErrInvalidPlan, err)
		}
	}

	switch {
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
	prof.OCPPVersion = identity.OCPPVersion

	if csmsURL, ok := p.CSMSURLs[identity.OCPPVersion]; ok {
		prof.CSMSURL = csmsURL
	}

	if prof.MeterInterval == none {
		prof.MeterInterval = MeterInterval
	}

	return prof
}
