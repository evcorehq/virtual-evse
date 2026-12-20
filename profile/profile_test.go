// SPDX-License-Identifier: MIT

package profile_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/evcorehq/virtual-evse/profile"
)

const (
	wsURL       = "ws://csms/"
	wssURL      = "wss://csms/"
	maxCurrentA = 32
	tooLongID   = 49
	badProfile  = 4
	negative    = -1
	zero        = 0
	oneEVSE     = 1
)

func valid() profile.Profile {
	return profile.Profile{
		OCPPVersion:       profile.OCPP16,
		StationID:         "cp001",
		CSMSURL:           wsURL,
		SecurityProfile:   profile.SecurityProfileBasic,
		BasicAuthPassword: "secret",
		EVSEs:             oneEVSE,
		ConnectorType:     "cType2",
		MaxCurrentA:       maxCurrentA,
		Vendor:            "evcore",
		Model:             "virtual-evse",
		FirmwareVersion:   "0.1",
	}
}

func TestValidate_valid(t *testing.T) {
	t.Parallel()

	for _, version := range []profile.Version{
		profile.OCPP16, profile.OCPP201, profile.OCPP21,
	} {
		prof := valid()
		prof.OCPPVersion = version

		err := prof.Validate()
		if err != nil {
			t.Errorf("version %s: %v", version, err)
		}
	}
}

func TestValidate_securityProfiles(t *testing.T) {
	t.Parallel()

	cases := map[int]string{
		profile.SecurityProfileNone:  wsURL,
		profile.SecurityProfileBasic: wsURL,
		profile.SecurityProfileTLS:   wssURL,
		profile.SecurityProfileMTLS:  wssURL,
	}
	for security, url := range cases {
		prof := valid()
		prof.SecurityProfile = security
		prof.CSMSURL = url

		err := prof.Validate()
		if err != nil {
			t.Errorf("security profile %d: %v", security, err)
		}
	}
}

type invalidCase struct {
	field  string
	change func(*profile.Profile)
}

func invalidCases() []invalidCase {
	const stationID, csmsURL = "StationID", "CSMSURL"

	return []invalidCase{
		{"OCPPVersion", func(p *profile.Profile) { p.OCPPVersion = "2.0" }},
		{stationID, func(p *profile.Profile) { p.StationID = "" }},
		{stationID, func(p *profile.Profile) {
			p.StationID = strings.Repeat("a", tooLongID)
		}},
		{stationID, func(p *profile.Profile) { p.StationID = "cp/1" }},
		{"SecurityProfile", func(p *profile.Profile) {
			p.SecurityProfile = badProfile
		}},
		{"SecurityProfile", func(p *profile.Profile) {
			p.SecurityProfile = negative
		}},
		{csmsURL, func(p *profile.Profile) { p.CSMSURL = "csms" }},
		{csmsURL, func(p *profile.Profile) { p.CSMSURL = "::" }},
		{csmsURL, func(p *profile.Profile) { p.CSMSURL = wssURL }},
		{csmsURL, func(p *profile.Profile) {
			p.SecurityProfile = profile.SecurityProfileTLS
		}},
		{"BasicAuthPassword", func(p *profile.Profile) {
			p.BasicAuthPassword = ""
		}},
		{"EVSEs", func(p *profile.Profile) { p.EVSEs = zero }},
		{"ConnectorType", func(p *profile.Profile) { p.ConnectorType = "" }},
		{"MaxCurrentA", func(p *profile.Profile) { p.MaxCurrentA = zero }},
		{"Vendor", func(p *profile.Profile) { p.Vendor = "" }},
		{"Model", func(p *profile.Profile) { p.Model = "" }},
	}
}

func TestValidate_invalid(t *testing.T) {
	t.Parallel()

	for _, test := range invalidCases() {
		prof := valid()
		test.change(&prof)

		err := prof.Validate()
		if !errors.Is(err, profile.ErrInvalidProfile) {
			t.Errorf("%s: got %v, want ErrInvalidProfile", test.field, err)

			continue
		}

		if !strings.Contains(err.Error(), test.field+":") {
			t.Errorf("error %q does not name %s", err, test.field)
		}
	}
}
