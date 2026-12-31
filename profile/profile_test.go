//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package profile_test

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/profile"
)

const (
	wsURL       = "ws://csms/"
	wssURL      = "wss://csms/"
	maxCurrentA = 32
	tooLongID   = 49
	longestID   = 48
	letter      = "a"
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
		BasicAuthPassword: "0123456789abcdef",
		EVSEs:             oneEVSE,
		ConnectorType:     "cType2",
		MaxCurrentA:       maxCurrentA,
		Phases:            profile.ThreePhases,
		DCPowerW:          zero,
		DCVoltageV:        zero,
		Vendor:            "evcore",
		Model:             "virtual-evse",
		FirmwareVersion:   "0.1",
		MeterInterval:     zero,
		CSMSRootCA:        "",
		Certificate:       "",
		CertificateKey:    "",
		OrganizationName:  "",
		CountryName:       "",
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

func TestValidate_limits(t *testing.T) {
	t.Parallel()

	const (
		longestPassword = 40
		longestName     = 20
		longestFirmware = 50
		leastCurrentA   = 0.1
		highCurrentA    = 3000 // no limit of OCPP
		mostEVSEs       = 100
	)

	changes := map[string]func(*profile.Profile){
		"every identity character": func(p *profile.Profile) {
			p.StationID = "aZ09*-_=+|@."
		},
		"longest identity": func(p *profile.Profile) {
			p.StationID = strings.Repeat(letter, longestID)
		},
		"longest boot fields": func(p *profile.Profile) {
			p.Vendor = strings.Repeat(letter, longestName)
			p.Model = strings.Repeat(letter, longestName)
			p.FirmwareVersion = strings.Repeat(letter, longestFirmware)
		},
		"least current": func(p *profile.Profile) {
			p.MaxCurrentA = leastCurrentA
		},
		"high current": func(p *profile.Profile) {
			p.MaxCurrentA = highCurrentA
			p.EVSEs = mostEVSEs
		},
		"last port": func(p *profile.Profile) {
			p.CSMSURL = "ws://csms:65535/a/path"
		},
		"IPv6": func(p *profile.Profile) { p.CSMSURL = "ws://[::1]:80/" },
		"other characters than ASCII": func(p *profile.Profile) {
			p.OCPPVersion = profile.OCPP201
			p.Vendor = "Señal"
		},
		"longest password": func(p *profile.Profile) {
			p.BasicAuthPassword = strings.Repeat(letter, longestPassword)
		},
		"meter values": func(p *profile.Profile) {
			p.OCPPVersion = profile.OCPP21
			p.MeterInterval = time.Minute
		},
		"no password without basic auth": func(p *profile.Profile) {
			p.SecurityProfile = profile.SecurityProfileNone
			p.BasicAuthPassword = ""
		},
	}
	for name, change := range changes {
		prof := valid()
		change(&prof)

		err := prof.Validate()
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestValidate_phases(t *testing.T) {
	t.Parallel()

	for phases, want := range map[int]int{
		zero:                profile.ThreePhases, // nobody said it
		profile.SinglePhase: profile.SinglePhase,
		profile.ThreePhases: profile.ThreePhases,
	} {
		prof := valid()
		prof.Phases = phases

		err := prof.Validate()
		if err != nil || prof.PhaseCount() != want {
			t.Errorf("%d: got %d, %v, want %d", phases, prof.PhaseCount(),
				err, want)
		}
	}
}

func TestIsDC(t *testing.T) {
	t.Parallel()

	const watt, volt = 50_000, 500

	prof := valid()
	if prof.IsDC() {
		t.Error("a charger without a DC power is a DC charger")
	}

	prof.DCPowerW, prof.DCVoltageV = watt, volt

	err := prof.Validate()
	if err != nil || !prof.IsDC() {
		t.Errorf("got %v and %t, want a DC charger", err, prof.IsDC())
	}
}

// fieldPhases is the name of a field.
const fieldPhases = "Phases"

type invalidCase struct {
	field  string
	change func(*profile.Profile)
}

func invalidCases() []invalidCase {
	const (
		stationID     = "StationID"
		csmsURL       = "CSMSURL"
		password      = "BasicAuthPassword"
		meterInterval = "MeterInterval"
		shortPassword = 15
		longPassword  = 41
		tooManyEVSEs  = 101
		twoPhases     = 2
	)

	return []invalidCase{
		{meterInterval, func(p *profile.Profile) {
			p.MeterInterval = negative * time.Minute
		}},
		{meterInterval, func(p *profile.Profile) {
			p.MeterInterval = time.Millisecond
		}},
		{"OCPPVersion", func(p *profile.Profile) { p.OCPPVersion = "2.0" }},
		{stationID, func(p *profile.Profile) { p.StationID = "" }},
		{stationID, func(p *profile.Profile) {
			p.StationID = strings.Repeat(letter, tooLongID)
		}},
		{stationID, func(p *profile.Profile) { p.StationID = "cp/1" }},
		{stationID, func(p *profile.Profile) { p.StationID = "cp:1" }},
		{stationID, func(p *profile.Profile) { p.StationID = "cp 1" }},
		{stationID, func(p *profile.Profile) { p.StationID = "cp#1" }},
		{stationID, func(p *profile.Profile) { p.StationID = "estación" }},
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
		{password, func(p *profile.Profile) { p.BasicAuthPassword = "" }},
		{password, func(p *profile.Profile) {
			p.BasicAuthPassword = strings.Repeat(letter, shortPassword)
		}},
		{password, func(p *profile.Profile) {
			p.BasicAuthPassword = strings.Repeat(letter, longPassword)
		}},
		{"EVSEs", func(p *profile.Profile) { p.EVSEs = zero }},
		{"EVSEs", func(p *profile.Profile) { p.EVSEs = tooManyEVSEs }},
		{"ConnectorType", func(p *profile.Profile) { p.ConnectorType = "" }},
		{fieldPhases, func(p *profile.Profile) { p.Phases = twoPhases }},
		{fieldPhases, func(p *profile.Profile) { p.Phases = negative }},
	}
}

func invalidDC() []invalidCase {
	const (
		power, voltage   = "DCPowerW", "DCVoltageV"
		watt             = 50_000
		volt             = 500
		lowVolt, highVol = 399, 1001
	)

	charger := func(watts, volts float64) func(*profile.Profile) {
		return func(p *profile.Profile) {
			p.DCPowerW, p.DCVoltageV = watts, volts
		}
	}

	return []invalidCase{
		{power, charger(negative, volt)},
		{power, charger(zero, volt)},
		{power, charger(math.NaN(), volt)},
		{power, charger(math.Inf(volt), volt)},
		{power, charger(math.MaxInt32+volt, volt)},
		{voltage, charger(watt, zero)},
		{voltage, charger(watt, lowVolt)},
		{voltage, charger(watt, highVol)},
		{voltage, charger(watt, math.NaN())},
		{fieldPhases, func(p *profile.Profile) {
			charger(watt, volt)(p)
			p.Phases = profile.SinglePhase
		}},
	}
}

func invalidBootFields() []invalidCase {
	const (
		vendor          = "Vendor"
		model           = "Model"
		tooLongName     = 21
		firmware        = "FirmwareVersion"
		tooLongFirmware = 51
	)

	return []invalidCase{
		{vendor, func(p *profile.Profile) { p.Vendor = "" }},
		{vendor, func(p *profile.Profile) {
			p.Vendor = strings.Repeat(letter, tooLongName)
		}},
		{vendor, func(p *profile.Profile) {
			p.Vendor = "ééééééééééé" // 11 characters, 22 bytes
		}},
		{model, func(p *profile.Profile) { p.Model = "" }},
		{model, func(p *profile.Profile) {
			p.Model = strings.Repeat(letter, tooLongName)
		}},
		{vendor, func(p *profile.Profile) { p.Vendor = "Señal" }},
		{model, func(p *profile.Profile) { p.Model = "a\tb" }},
		{firmware, func(p *profile.Profile) { p.FirmwareVersion = "" }},
		{firmware, func(p *profile.Profile) {
			p.FirmwareVersion = strings.Repeat(letter, tooLongFirmware)
		}},
	}
}

func TestValidate_invalidCurrent(t *testing.T) {
	t.Parallel()

	const (
		roundsToNothing = 0.04
		manyEVSEs       = 2 // together they have an infinite current
	)

	for _, current := range []float64{
		zero, negative, roundsToNothing, math.NaN(), math.Inf(oneEVSE),
		math.MaxFloat64,
	} {
		prof := valid()
		prof.MaxCurrentA = current
		prof.EVSEs = manyEVSEs

		err := prof.Validate()
		if !errors.Is(err, profile.ErrInvalidProfile) {
			t.Errorf("%g: got %v, want ErrInvalidProfile", current, err)
		}
	}
}

// Each of these would change the meaning of a file that EVerest reads, or the
// address that it connects to.
func TestValidate_invalidText(t *testing.T) {
	t.Parallel()

	for _, connector := range []string{`c"Type2`, `cType2\`, "cType2\n"} {
		prof := valid()
		prof.ConnectorType = connector

		err := prof.Validate()
		if !errors.Is(err, profile.ErrInvalidProfile) {
			t.Errorf("%q: got %v, want ErrInvalidProfile", connector, err)
		}
	}

	for _, csms := range []string{
		"ws://:8081/", "ws://csms/?a=b", "ws://csms/?", "ws://csms/#a",
		"ws://user:secret@csms/", "ws://csms/a path/", "ws://csms/\u00a0",
		"ws://csms:0/", "ws://csms:65536/", "ws://csms:99999999999999999999/",
		"WS://csms/",
	} {
		prof := valid()
		prof.CSMSURL = csms

		err := prof.Validate()
		if !errors.Is(err, profile.ErrInvalidProfile) {
			t.Errorf("%q: got %v, want ErrInvalidProfile", csms, err)
		}
	}
}

// An error can go to a log, so it must not have the password.
func TestValidate_hidesPassword(t *testing.T) {
	t.Parallel()

	for _, csms := range []string{
		"ws://user:secret@csms/", "ws://user:secret@csms/?a=b",
		"ws://user:secret@csms:bad/", "ws://user:secret@:80/",
	} {
		prof := valid()
		prof.CSMSURL = csms

		err := prof.Validate()
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%q: got %v, want an error without the password",
				csms, err)
		}
	}
}

func TestValidate_invalid(t *testing.T) {
	t.Parallel()

	for _, test := range slices.Concat(
		invalidCases(), invalidDC(), invalidBootFields(),
	) {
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
