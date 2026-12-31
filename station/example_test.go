//go:build unix && !functional && !integration

// SPDX-License-Identifier: MIT

package station_test

import (
	"fmt"
	"time"

	"github.com/evcorehq/virtual-evse/backend"
	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/station"
)

// Configure an OCPP 1.6 station that runs EVerest on this host. Start,
// PlugIn, PresentToken and Unplug then drive one charging session.
func ExampleNew() {
	const (
		maxCurrentA = 32
		carCurrentA = 16
		oneEVSE     = 1
		notDC       = 0
	)

	vevse, err := station.New(station.Config{
		Profile: profile.Profile{
			OCPPVersion:       profile.OCPP16,
			StationID:         "cp-example",
			CSMSURL:           "ws://csms.example:8180/",
			SecurityProfile:   profile.SecurityProfileNone,
			BasicAuthPassword: "",
			EVSEs:             oneEVSE,
			ConnectorType:     "cType2",
			MaxCurrentA:       maxCurrentA,
			Phases:            profile.ThreePhases,
			DCPowerW:          notDC,
			DCVoltageV:        notDC,
			Vendor:            "example vendor",
			Model:             "virtual-evse",
			FirmwareVersion:   "0.1",
			MeterInterval:     time.Minute,
			CSMSRootCA:        "",
			Certificate:       "",
			CertificateKey:    "",
			OrganizationName:  "",
			CountryName:       "",
		},
		Dir:        "/var/lib/vevse/cp-example",
		EVerestDir: "",
		Runtime:    &backend.Process{Prefix: "", Broker: ""},
		Dial: station.DialBroker(backend.BrokerAddress,
			"vevse-cp-example"),
		Demand: carsim.Demand{
			CurrentA: carCurrentA,
			Phases:   carsim.ThreePhases,
		},
		Relay: false,
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(vevse.Profile().StationID)
	// Output:
	// cp-example
}
