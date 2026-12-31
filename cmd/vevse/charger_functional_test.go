//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/evcorehq/virtual-evse/charger"
	"github.com/evcorehq/virtual-evse/vevseapi"
)

const (
	argCharger = "--charger"
	publicPost = "public-22kw"
)

func TestChargerList(t *testing.T) {
	t.Parallel()

	got := runCLI(t, flagCharger, cmdList)

	for _, row := range []string{
		"home-7kw         1      cType2     32 A     1       7.4 kW",
		"ultra-350kw      2      cCCS2      500 A    DC      350.0 kW",
	} {
		if got.code != exitOK || !strings.Contains(got.stdout, row) {
			t.Errorf("got %+v, want %q", got, row)
		}
	}

	got = runCLI(t, flagCharger, cmdList, argOutput, outputJSON)
	if got.code != exitOK || !strings.Contains(got.stdout, `"power_w"`) {
		t.Errorf("got %+v, want JSON", got)
	}
}

func TestCharger_unknown(t *testing.T) {
	t.Parallel()

	got := runCLI(t, cmdStation, cmdStart, argProfile, profileFile(t),
		argCharger, "home")
	if got.code != exitUsage || !strings.Contains(got.stderr, "charger list") {
		t.Errorf("got %+v, want exit code %d", got, exitUsage)
	}
}

func wantHardware(t *testing.T, got *vevseapi.Profile, evses int32) {
	t.Helper()

	want, err := charger.Find(publicPost)
	if err != nil {
		t.Fatal(err)
	}

	if got.GetEvses() != evses || got.GetModel() != want.Name ||
		got.GetConnectorType() != want.ConnectorType ||
		int(got.GetPhases()) != want.Phases || got.GetVendor() == "" {
		t.Errorf("got %v, want %+v", got, want)
	}
}

// The form of a station offers every type, and nothing first.
func TestCharger_stationForm(t *testing.T) {
	t.Parallel()

	form := testForms().Station
	place := fieldAt(t, form.Fields, flagCharger)
	choices := form.Fields[place].Choices

	if len(choices) != header+len(charger.All()) ||
		choices[noEnd].Value != "" {
		t.Errorf("the choices are %v", choices)
	}

	values := valuesOf(form.Fields)
	values[fieldAt(t, form.Fields, flagProfile)] = profileFile(t)
	values[place] = publicPost

	got, err := form.Read(values)
	if err != nil {
		t.Fatal(err)
	}

	wantHardware(t, got.GetProfile(), twoEVSEs)

	// Nothing again leaves the hardware of the profile.
	values[place] = ""

	got, err = form.Read(values)
	if err != nil || got.GetProfile().GetEvses() != firstEVSE {
		t.Errorf("got %v, %v, want the profile", got, err)
	}
}

// A station of a fleet has one EVSE, also with a charger that has two.
func TestCharger_configFile(t *testing.T) {
	t.Parallel()

	got, err := planOf(t, argConfig, configFile(t,
		"charger: "+publicPost+"\n"+wholeFleet))
	if err != nil {
		t.Fatal(err)
	}

	wantHardware(t, got.GetProfile(), onlyEVSE)

	_, err = planOf(t, argConfig, configFile(t, "charger: home\n"))
	if !errors.Is(err, charger.ErrUnknown) || !errors.Is(err, errUsage) {
		t.Errorf("got %v, want ErrUnknown", err)
	}
}
