// SPDX-License-Identifier: MIT

package fleet

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/evcorehq/virtual-evse/carsim"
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

	allShares = 100 // percent
)

// Plan says what a fleet is and does.
type Plan struct {
	// Profile is shared by every station. Its StationID is the start of
	// each identity: "cp" with 100 stations gives cp001 to cp100. A fleet
	// needs one EVSE. It has no certificate: StationCA makes one for each
	// station.
	Profile profile.Profile
	// StationCA issues the client certificate of each station, nil for none.
	// Security profile 3 needs it, or an Enrolment.
	StationCA *StationCA
	// Enrolment lets the CSMS sign the certificates, nil for not. It needs an
	// [Operator], and security profile 3 in the profile.
	Enrolment *Enrolment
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
	// Cars takes the place of Script: each session draws one car, whose
	// script it runs (ADR 0019). The shares of the cars add up to 100.
	Cars []Car
	// Demand is the power that each of Cars draws until its script says
	// otherwise. Without Cars it has no effect: the launched station has a
	// demand of its own.
	Demand carsim.Demand
	// Sessions is the number of sessions per station; 0 goes on until the
	// fleet stops.
	Sessions int
	// Ramp is the time over which the stations start.
	Ramp time.Duration
	// Speed is the speed of the waits in the script (see package pace).
	Speed int
	// Random holds the random events, nil for none. They need a script or
	// cars.
	Random chance.Table
	// Seed fixes the draws of the random versions, cars and events.
	Seed uint64
}

// Car is a kind of car that comes to charge, with its driver.
type Car struct {
	// Name is unique in the fleet.
	Name string
	// Share is the chance that a session has this car, in percent.
	Share int
	// Script is what the car and its driver do in a session.
	Script script.Script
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
	case len(p.Random) > none && p.isIdle():
		return invalid("random events need a script or cars")
	case p.RandomVersions && len(p.Versions) == none:
		return invalid("random versions need a list of versions")
	default:
		return p.checkRest()
	}
}

// ProfileOf returns the profile of one station: the profile of the plan with
// the identity, the version and the CSMS address of the station. With an
// Enrolment it is the one that the station starts with.
func (p Plan) ProfileOf(identity Identity) profile.Profile {
	prof := p.targetOf(identity)

	if p.Enrolment != nil {
		prof.SecurityProfile = profile.SecurityProfileTLS
		prof.CSMSURL = cmp.Or(p.Enrolment.CSMSURL, prof.CSMSURL)
	}

	return prof
}

// targetOf returns the profile of one station once it is enrolled.
func (p Plan) targetOf(identity Identity) profile.Profile {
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

func (p Plan) checkRest() error {
	err := p.checkCars()
	if err != nil {
		return err
	}

	return p.checkProfile()
}

// isIdle says whether the stations have nothing to do.
func (p Plan) isIdle() bool {
	return len(p.Script) == none && len(p.Cars) == none
}

// carOf returns the car of a session. Without cars every session has the
// same one, which has no name and runs the script of the plan. station and
// session count from 1.
func (p Plan) carOf(station, session int) Car {
	if len(p.Cars) == none {
		return Car{Name: "", Share: allShares, Script: p.Script}
	}

	shares := make([]int, len(p.Cars))
	for index, car := range p.Cars {
		shares[index] = car.Share
	}

	return p.Cars[chance.Share(p.Seed, station, session, shares)]
}

// check checks a car, and that its name is not one of those before it.
func (c Car) check(before []Car) error {
	switch {
	case slices.ContainsFunc(before, func(other Car) bool {
		return other.Name == c.Name
	}):
		return invalid("the car %q is there twice", c.Name)
	case c.Name == "":
		return invalid("a car has no name")
	case c.Share < one || c.Share > allShares:
		return invalid("the car %q has a share of %d%%, not 1%% to 100%%",
			c.Name, c.Share)
	case len(c.Script) == none:
		return invalid("the car %q has no script", c.Name)
	default:
		return nil
	}
}

func (p Plan) checkCars() error {
	switch {
	case len(p.Cars) == none:
		return nil
	case len(p.Script) > none:
		return invalid("a fleet has a script or cars, not both")
	case len(p.Cars) > allShares: // check compares every name
		return invalid("a fleet has at most %d cars", allShares)
	default:
	}

	err := p.Demand.Validate()
	if err != nil {
		return fmt.Errorf(wrapPlan, ErrInvalidPlan, err)
	}

	sum := none

	for index, car := range p.Cars {
		err = car.check(p.Cars[:index])
		if err != nil {
			return err
		}

		sum += car.Share
	}

	if sum != allShares {
		return invalid("the shares of the cars add up to %d%%, not 100%%",
			sum)
	}

	return nil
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

	err = p.checkCertificates(last)
	if err != nil {
		return err
	}

	err = p.checkStation(last)
	if err != nil {
		return err
	}

	// A version is wrong also when no station has it.
	for _, version := range p.Versions {
		last.OCPPVersion = version

		err = p.checkStation(last)
		if err != nil {
			return err
		}
	}

	if p.Profile.EVSEs != onlyEVSE {
		return invalid("a fleet station has 1 EVSE, not %d", p.Profile.EVSEs)
	}

	return nil
}

// checkCertificates checks what no single station shows: that each one has a
// certificate of its own. last has the longest identity.
func (p Plan) checkCertificates(last Identity) error {
	switch {
	case p.Profile.Certificate != "" || p.Profile.CertificateKey != "":
		return invalid("the stations cannot share a certificate; a " +
			"station CA gives each one its own")
	case p.StationCA != nil &&
		p.ProfileOf(last).SerialNumber() != last.StationID:
		return invalid("%q is too long for the serial number in a "+
			"certificate", last.StationID)
	case p.StationCA == nil && p.Enrolment == nil &&
		p.Profile.SecurityProfile == profile.SecurityProfileMTLS:
		return invalid("security profile 3 needs a station CA or an " +
			"enrolment")
	default:
		return p.checkEnrolment(last)
	}
}

func (p Plan) checkStation(identity Identity) error {
	prof, err := p.WithCertificate(p.ProfileOf(identity))
	if err == nil {
		err = prof.Validate()
	}

	// The enrolment brings the certificate, so only the address of profile 3
	// is left to check. Profile 2 has the same rule for it.
	if err == nil && p.Enrolment != nil {
		prof.CSMSURL = p.targetOf(identity).CSMSURL
		err = prof.Validate()
	}

	if err != nil {
		return fmt.Errorf(wrapPlan, ErrInvalidPlan, err)
	}

	return nil
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidPlan, fmt.Sprintf(format, args...))
}
