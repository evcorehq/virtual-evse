//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package fleet_test

import (
	"fmt"

	"github.com/evcorehq/virtual-evse/fleet"
	"github.com/evcorehq/virtual-evse/profile"
)

// The CSMS must know the stations and cards of a fleet before it starts.
// The stations take the versions in sequence.
func ExamplePlan_Identities() {
	const (
		count = 4
	)

	var plan fleet.Plan

	plan.Profile.StationID = "cp"
	plan.Count = count
	plan.Versions = []profile.Version{
		profile.OCPP16, profile.OCPP201, profile.OCPP21,
	}

	for _, one := range plan.Identities() {
		fmt.Println(one.StationID, one.Card, one.OCPPVersion)
	}

	// Output:
	// cp001 EC000001 1.6
	// cp002 EC000002 2.0.1
	// cp003 EC000003 2.1
	// cp004 EC000004 1.6
}

// ProfileOf shows with which profile each station of a fleet starts: here
// every OCPP version has a CSMS address of its own.
func ExamplePlan_ProfileOf() {
	const (
		count = 2
	)

	var plan fleet.Plan

	plan.Profile.StationID = "cp"
	plan.Count = count
	plan.Versions = []profile.Version{profile.OCPP16, profile.OCPP21}
	plan.CSMSURLs = map[profile.Version]string{
		profile.OCPP16: "ws://old.example/",
		profile.OCPP21: "ws://new.example/",
	}

	for _, one := range plan.Identities() {
		prof := plan.ProfileOf(one)
		fmt.Println(prof.StationID, prof.OCPPVersion, prof.CSMSURL)
	}

	// Output:
	// cp001 1.6 ws://old.example/
	// cp002 2.1 ws://new.example/
}
