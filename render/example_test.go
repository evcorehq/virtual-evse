//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package render_test

import (
	"fmt"
	"strings"
	"time"

	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/render"
)

// Render the EVerest files of an OCPP 1.6 station with one AC EVSE.
func ExampleRender() {
	const (
		maxCurrentA = 32
		oneEVSE     = 1
		notDC       = 0
	)

	files, err := render.Render(profile.Profile{
		OCPPVersion:       profile.OCPP16,
		StationID:         "cp-example",
		CSMSURL:           "ws://csms.example:8081/",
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
	}, "/var/lib/vevse/cp-example")
	if err != nil {
		fmt.Println(err)

		return
	}

	_, hasSettings := files[render.OCPP16File]
	manager := string(files[render.ManagerFile])

	fmt.Println(hasSettings)
	fmt.Println(strings.Contains(manager, "Mode: Only1.6"))
	fmt.Println(strings.Contains(manager,
		`UserConfigPath: "/var/lib/vevse/cp-example/ocpp16.json"`))
	// Output:
	// true
	// true
	// true
}
