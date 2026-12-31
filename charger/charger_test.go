//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package charger_test

import (
	"errors"
	"testing"

	"github.com/evcorehq/virtual-evse/charger"
	"github.com/evcorehq/virtual-evse/profile"
)

// noInterval sends no meter values.
const noInterval = 0

// Every type gives a station that starts: its name fits the model of each
// OCPP version, and its hardware fits the profile.
func TestAll(t *testing.T) {
	t.Parallel()

	seen := map[string]bool{}

	for _, kind := range charger.All() {
		err := profile.Profile{
			OCPPVersion:       profile.OCPP16,
			StationID:         "cp001",
			CSMSURL:           "ws://localhost/",
			SecurityProfile:   profile.SecurityProfileNone,
			BasicAuthPassword: "",
			EVSEs:             kind.EVSEs,
			ConnectorType:     kind.ConnectorType,
			MaxCurrentA:       kind.MaxCurrentA,
			Phases:            kind.Phases,
			DCPowerW:          kind.DCPowerW,
			DCVoltageV:        kind.DCVoltageV,
			Vendor:            "evcore",
			Model:             kind.Name,
			FirmwareVersion:   "0.1",
			MeterInterval:     noInterval,
			CSMSRootCA:        "",
			Certificate:       "",
			CertificateKey:    "",
			OrganizationName:  "",
			CountryName:       "",
		}.Validate()
		if err != nil || seen[kind.Name] || kind.About == "" {
			t.Errorf("%+v: %v, or its name is not the only one", kind, err)
		}

		seen[kind.Name] = true
	}
}

func TestFind_unknown(t *testing.T) {
	t.Parallel()

	_, err := charger.Find("home")
	if !errors.Is(err, charger.ErrUnknown) {
		t.Errorf("got %v, want ErrUnknown", err)
	}
}
