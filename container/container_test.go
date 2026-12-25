//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package container

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/station"
)

const (
	oneEVSE  = 1
	noEVSE   = 0
	twoPhase = 2
	maxA     = 32
	carA     = 16
)

func noRunner(context.Context, string, ...string) (string, error) {
	return "", nil
}

func validConfig() Config {
	return Config{
		Profile: profile.Profile{
			OCPPVersion:       profile.OCPP16,
			StationID:         "cp001",
			CSMSURL:           "ws://csms.example:9000/",
			SecurityProfile:   profile.SecurityProfileNone,
			BasicAuthPassword: "",
			EVSEs:             oneEVSE,
			ConnectorType:     "cType2",
			MaxCurrentA:       maxA,
			Vendor:            "evcore",
			Model:             "virtual-evse",
			FirmwareVersion:   "0.1",
		},
		Demand:  carsim.Demand{CurrentA: carA, Phases: carsim.ThreePhases},
		DataDir: "/var/lib/vevse",
		Image:   "virtual-evse:test",
		User:    "",
		Run:     noRunner,
		Dial:    Dial,
	}
}

func TestNew_invalidConfig(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*Config){
		"profile":       func(c *Config) { c.Profile.EVSEs = noEVSE },
		"demand":        func(c *Config) { c.Demand.Phases = twoPhase },
		"relative dir":  func(c *Config) { c.DataDir = "data" },
		"dot station":   func(c *Config) { c.Profile.StationID = ".." },
		"no image":      func(c *Config) { c.Image = "" },
		"no runner":     func(c *Config) { c.Run = nil },
		"no dial":       func(c *Config) { c.Dial = nil },
		"loopback CSMS": func(c *Config) { c.Profile.CSMSURL = "ws://[::1]/" },
	} {
		cfg := validConfig()
		change(&cfg)

		_, err := New(cfg)
		if !errors.Is(err, station.ErrInvalidConfig) {
			t.Errorf("%s: got %v, want ErrInvalidConfig", name, err)
		}
	}
}

func TestNew_loopbackCSMS(t *testing.T) {
	t.Parallel()

	for csmsURL, loopback := range map[string]bool{
		"ws://localhost:9000/":            true,
		"ws://LOCALHOST/":                 true,
		"ws://csms.localhost/":            true,
		"ws://127.0.0.1:9000/":            true,
		"ws://127.1.2.3/":                 true,
		"ws://host.docker.internal:9000/": false,
		"ws://10.0.0.7:9000/":             false,
		"ws://localhost.example/":         false,
	} {
		cfg := validConfig()
		cfg.Profile.CSMSURL = csmsURL

		_, err := New(cfg)
		if errors.Is(err, ErrLoopbackCSMS) != loopback {
			t.Errorf("%s: got %v, want loopback %t", csmsURL, err, loopback)
		}
	}
}

func TestContainerName(t *testing.T) {
	t.Parallel()

	for stationID, want := range map[string]string{
		"cp001":       "vevse-cp001",
		"A*b=c+d|e@f": "vevse-A-b-c-d-e-f",
		"x_y.z-1":     "vevse-x_y.z-1",
	} {
		if got := containerName(stationID); got != want {
			t.Errorf("%s: got %s, want %s", stationID, got, want)
		}
	}
}

func TestMountSpec_quotesAComma(t *testing.T) {
	t.Parallel()

	const want = `type=bind,"source=/tmp/a,b",target=/x`
	if got := mountSpec("/tmp/a,b", "/x"); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestEVSENumber(t *testing.T) {
	t.Parallel()

	for evse, want := range map[int]int32{
		oneEVSE: oneEVSE, noEVSE: noEVSE, -oneEVSE: noEVSE,
	} {
		if got := evseNumber(evse); got != want {
			t.Errorf("%d: got %d, want %d", evse, got, want)
		}
	}

	if math.MaxInt > math.MaxInt32 && evseNumber(math.MaxInt) != noEVSE {
		t.Error("a number above int32 must name no EVSE")
	}
}
