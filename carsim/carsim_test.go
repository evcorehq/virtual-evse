//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package carsim_test

import (
	"errors"
	"math"
	"testing"

	"github.com/evcorehq/virtual-evse/carsim"
)

const (
	amps       = 16
	someAmps   = 6.5
	noAmps     = 0
	minusAmps  = -1
	twoPhases  = 2
	connector1 = 1
)

func TestDemandValidate(t *testing.T) {
	t.Parallel()

	one := carsim.SinglePhase
	tests := []struct {
		name    string
		current float64
		phases  int
		want    error
	}{
		{"one phase", amps, one, nil},
		{"three phases", someAmps, carsim.ThreePhases, nil},
		{"zero current", noAmps, one, carsim.ErrInvalidDemand},
		{"negative current", minusAmps, one, carsim.ErrInvalidDemand},
		{"NaN current", math.NaN(), one, carsim.ErrInvalidDemand},
		{"endless current", math.Inf(one), one, carsim.ErrInvalidDemand},
		{"two phases", amps, twoPhases, carsim.ErrInvalidDemand},
	}

	for _, test := range tests {
		demand := carsim.Demand{CurrentA: test.current, Phases: test.phases}

		err := demand.Validate()
		if !errors.Is(err, test.want) {
			t.Errorf("%s: got %v, want %v", test.name, err, test.want)
		}
	}
}

func TestFault(t *testing.T) {
	t.Parallel()

	want := carsim.Command{
		Topic: "everest_external/nodered/1/carsim/cmd/" +
			"modify_charging_session",
		Payload: "rcd_current 30;sleep 36000",
	}
	if got := carsim.Fault(connector1); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestPlugInAndSetDemandRefuseBadDemand(t *testing.T) {
	t.Parallel()

	bad := carsim.Demand{CurrentA: noAmps, Phases: carsim.SinglePhase}

	_, err := carsim.PlugIn(connector1, bad)
	if !errors.Is(err, carsim.ErrInvalidDemand) {
		t.Errorf("PlugIn: got %v, want ErrInvalidDemand", err)
	}

	_, err = carsim.SetDemand(connector1, bad)
	if !errors.Is(err, carsim.ErrInvalidDemand) {
		t.Errorf("SetDemand: got %v, want ErrInvalidDemand", err)
	}
}

// The commands are those of EVerest's own simulation page (nodered) for DC.
func TestDC(t *testing.T) {
	t.Parallel()

	const (
		execute = "execute_charging_session"
		modify  = "modify_charging_session"
		charge  = "iso_start_v2g_session dc;iso_wait_pwr_ready;" +
			"iso_dc_power_on;iso_wait_for_stop 36000;sleep 36000"
	)

	for _, test := range []struct {
		got           carsim.Command
		topic, wanted string
	}{
		{
			carsim.PlugInDC(connector1), execute,
			"sleep 1;iso_wait_slac_matched;" + charge,
		},
		{
			carsim.PauseDC(connector1), modify,
			"iso_pause_charging;iso_wait_for_resume",
		},
		{
			carsim.ResumeDC(connector1), modify,
			"iso_start_bcb_toggle 3;iso_wait_pwm_is_running;" + charge,
		},
		{
			carsim.UnplugDC(connector1), modify,
			"iso_stop_charging;iso_wait_v2g_session_stopped;unplug",
		},
	} {
		want := carsim.Command{
			Topic:   "everest_external/nodered/1/carsim/cmd/" + test.topic,
			Payload: test.wanted,
		}
		if test.got != want {
			t.Errorf("got %+v, want %+v", test.got, want)
		}
	}
}
