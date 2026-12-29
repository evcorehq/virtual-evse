//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package fleet_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/evcorehq/virtual-evse/chance"
	"github.com/evcorehq/virtual-evse/fleet"
	"github.com/evcorehq/virtual-evse/pace"
	"github.com/evcorehq/virtual-evse/profile"
)

const (
	none = 0
	one  = 1
)

func validPlan() fleet.Plan {
	const (
		maxCurrentA = 32
		oneEVSE     = 1
	)

	return fleet.Plan{
		Profile: profile.Profile{
			OCPPVersion:       profile.OCPP16,
			StationID:         "cp",
			CSMSURL:           "ws://csms/",
			SecurityProfile:   profile.SecurityProfileNone,
			BasicAuthPassword: "",
			EVSEs:             oneEVSE,
			ConnectorType:     "cType2",
			MaxCurrentA:       maxCurrentA,
			Vendor:            "evcore",
			Model:             "virtual-evse",
			FirmwareVersion:   "0.1",
			MeterInterval:     none,
		},
		Versions: nil, RandomVersions: false, CSMSURLs: nil,
		Count: fleet.MaxCount, Script: nil, Sessions: none, Ramp: none,
		Speed: pace.MinSpeed, Random: nil, Seed: none,
	}
}

func TestPlan_validate(t *testing.T) {
	t.Parallel()

	const (
		minusOne = -1
		tooMany  = fleet.MaxCount + 1
		tooFast  = pace.MaxSpeed + 1
		twoEVSEs = 2
	)

	err := validPlan().Validate()
	if err != nil {
		t.Errorf("valid plan: %v", err)
	}

	for name, change := range map[string]func(*fleet.Plan){
		"too many":  func(p *fleet.Plan) { p.Count = tooMany },
		"none":      func(p *fleet.Plan) { p.Count = none },
		"sessions":  func(p *fleet.Plan) { p.Sessions = minusOne },
		"ramp":      func(p *fleet.Plan) { p.Ramp = minusOne },
		"speed":     func(p *fleet.Plan) { p.Speed = tooFast },
		"no vendor": func(p *fleet.Plan) { p.Profile.Vendor = "" },
		"two EVSEs": func(p *fleet.Plan) { p.Profile.EVSEs = twoEVSEs },
		"unknown version": func(p *fleet.Plan) {
			p.Versions = []profile.Version{profile.OCPP21, "3"}
			p.Count = one
		},
		"random, no list": func(p *fleet.Plan) { p.RandomVersions = true },
		"address of no station": func(p *fleet.Plan) {
			p.CSMSURLs = map[profile.Version]string{profile.OCPP21: "ws://b/"}
		},
		"wrong address": func(p *fleet.Plan) {
			p.CSMSURLs = map[profile.Version]string{profile.OCPP16: "csms"}
		},
		"no script": func(p *fleet.Plan) {
			p.Random = chance.Table{chance.Reboot: one}
		},
		"mutual TLS":     func(p *fleet.Plan) { useMTLS(&p.Profile) },
		"identity chars": func(p *fleet.Plan) { p.Profile.StationID = "cp/" },
	} {
		plan := validPlan()
		change(&plan)

		err = plan.Validate()
		if !errors.Is(err, fleet.ErrInvalidPlan) {
			t.Errorf("%s: got %v, want ErrInvalidPlan", name, err)
		}
	}
}

func TestPlan_randomVersions(t *testing.T) {
	t.Parallel()

	const seed, other = 7, 8

	plan := validPlan()
	plan.Profile.OCPPVersion = "" // the list wins
	plan.RandomVersions = true
	plan.Seed = seed
	plan.Versions = []profile.Version{
		profile.OCPP16, profile.OCPP201, profile.OCPP21,
	}

	err := plan.Validate()
	if err != nil {
		t.Fatal(err)
	}

	drawn := plan.Identities()
	if !slices.Equal(drawn, plan.Identities()) {
		t.Error("the same seed gives other versions")
	}

	checkShares(t, plan.Versions, drawn)

	plan.Seed = other
	if slices.Equal(drawn, plan.Identities()) {
		t.Error("another seed gives the same versions")
	}
}

// checkShares checks that the 100 stations are shared out about evenly.
func checkShares(
	t *testing.T, versions []profile.Version, drawn []fleet.Identity,
) {
	t.Helper()

	const least, most = 20, 47

	counts := map[profile.Version]int{}
	for _, one := range drawn {
		counts[one.OCPPVersion]++
	}

	for _, version := range versions {
		if counts[version] < least || counts[version] > most {
			t.Errorf("%d of 100 stations speak %s", counts[version], version)
		}
	}
}

func useMTLS(prof *profile.Profile) {
	prof.SecurityProfile = profile.SecurityProfileMTLS
	prof.CSMSURL = "wss://csms/"
}

func TestAnswers_averageOfNone(t *testing.T) {
	t.Parallel()

	var answers fleet.Answers

	if got := answers.Average(); got != none {
		t.Errorf("average of no answer = %v, want 0", got)
	}
}
