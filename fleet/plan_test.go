//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package fleet_test

import (
	"errors"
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
		"too many":   func(p *fleet.Plan) { p.Count = tooMany },
		"none":       func(p *fleet.Plan) { p.Count = none },
		"sessions":   func(p *fleet.Plan) { p.Sessions = minusOne },
		"ramp":       func(p *fleet.Plan) { p.Ramp = minusOne },
		"speed":      func(p *fleet.Plan) { p.Speed = tooFast },
		"no vendor":  func(p *fleet.Plan) { p.Profile.Vendor = "" },
		"two EVSEs":  func(p *fleet.Plan) { p.Profile.EVSEs = twoEVSEs },
		"OCPP 2.0.1": func(p *fleet.Plan) { useOCPP201(&p.Profile) },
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

func useOCPP201(prof *profile.Profile) {
	prof.OCPPVersion = profile.OCPP201
	prof.MeterInterval = none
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
