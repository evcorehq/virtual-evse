//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package profile_test

import (
	"fmt"

	"github.com/evcorehq/virtual-evse/profile"
)

// A station with one AC EVSE that speaks OCPP 2.0.1 with Basic
// authentication over plain WebSocket (security profile 1).
func ExampleProfile_Validate() {
	const noMeterValues = 0

	const (
		maxCurrentA = 32
		oneEVSE     = 1
		notDC       = 0
	)

	station := profile.Profile{
		OCPPVersion:       profile.OCPP201,
		StationID:         "cp-example",
		CSMSURL:           "ws://localhost:8081/",
		SecurityProfile:   profile.SecurityProfileBasic,
		BasicAuthPassword: "0123456789abcdef",
		EVSEs:             oneEVSE,
		ConnectorType:     "cType2",
		MaxCurrentA:       maxCurrentA,
		Phases:            profile.ThreePhases,
		DCPowerW:          notDC,
		DCVoltageV:        notDC,
		Vendor:            "evcore",
		Model:             "virtual-evse",
		FirmwareVersion:   "0.1",
		MeterInterval:     noMeterValues,
		CSMSRootCA:        "",
		Certificate:       "",
		CertificateKey:    "",
		OrganizationName:  "",
		CountryName:       "",
	}

	fmt.Println(station.Validate())

	station.CSMSURL = "wss://localhost:8443/"
	fmt.Println(station.Validate())
	// Output:
	// <nil>
	// invalid station profile: CSMSURL: security profile 1 needs ws, not "wss"
}
