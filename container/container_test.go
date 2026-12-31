//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package container

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/station"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
)

const (
	oneEVSE  = 1
	noEVSE   = 0
	twoPhase = 2
	maxA     = 32
	carA     = 16

	noInterval = 0

	watt = 50_000
	volt = 500
)

func noRunner(context.Context, string, ...string) (string, error) {
	return "", nil
}

// absoluteDir returns a folder that is absolute on the system of the test. A
// path without a drive is not absolute on Windows.
func absoluteDir() string {
	const dir = "/var/lib/vevse"

	if runtime.GOOS == "windows" {
		return "C:" + dir
	}

	return dir
}

func validConfig() Config {
	return Config{
		Relay: false,
		Profile: profile.Profile{
			OCPPVersion:       profile.OCPP16,
			StationID:         "cp001",
			CSMSURL:           "ws://csms.example:9000/",
			SecurityProfile:   profile.SecurityProfileNone,
			BasicAuthPassword: "",
			EVSEs:             oneEVSE,
			ConnectorType:     "cType2",
			MaxCurrentA:       maxA,
			Phases:            profile.ThreePhases,
			DCPowerW:          noInterval,
			DCVoltageV:        noInterval,
			Vendor:            "evcore",
			Model:             "virtual-evse",
			FirmwareVersion:   "0.1",
			MeterInterval:     noInterval,
			CSMSRootCA:        "",
			Certificate:       "",
			CertificateKey:    "",
			OrganizationName:  "",
			CountryName:       "",
		},
		Demand:  carsim.Demand{CurrentA: carA, Phases: carsim.ThreePhases},
		DataDir: absoluteDir(),
		Folder:  "",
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
		"ws://0.0.0.0:9000/":              true,
		"ws://[::]:9000/":                 true,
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
		"cp001":         "vevse-cp001",
		"A*b=c+d|e@f":   "vevse.A-b-c-d-e-f-c8b9e4d3",
		"cp+1":          "vevse.cp-1-7b8812f2",
		"cp-1":          "vevse-cp-1",
		"cp-1-7b8812f2": "vevse-cp-1-7b8812f2",
		"x_y.z-1":       "vevse-x_y.z-1",
	} {
		if got := containerName(stationID); got != want {
			t.Errorf("%s: got %s, want %s", stationID, got, want)
		}
	}
}

// profileOf passes on every field.
func TestProfileOf(t *testing.T) {
	t.Parallel()

	const (
		evses    = 2
		current  = 32
		interval = 90 * time.Second
	)

	got := profileOf(profile.Profile{
		OCPPVersion:       profile.OCPP201,
		StationID:         "id",
		CSMSURL:           "url",
		SecurityProfile:   profile.SecurityProfileBasic,
		BasicAuthPassword: "password",
		EVSEs:             evses,
		ConnectorType:     "connector",
		MaxCurrentA:       current,
		Phases:            profile.ThreePhases,
		DCPowerW:          watt,
		DCVoltageV:        volt,
		Vendor:            "vendor",
		Model:             "model",
		FirmwareVersion:   "firmware",
		MeterInterval:     interval,
		CSMSRootCA:        "root",
		Certificate:       "certificate",
		CertificateKey:    "key",
		OrganizationName:  "owner",
		CountryName:       "ES",
	})
	want := &vevseapi.Profile{
		OcppVersion:       "2.0.1",
		StationId:         "id",
		CsmsUrl:           "url",
		SecurityProfile:   profile.SecurityProfileBasic,
		BasicAuthPassword: "password",
		Evses:             evses,
		ConnectorType:     "connector",
		MaxCurrentA:       current,
		Phases:            profile.ThreePhases,
		DcPowerW:          watt,
		DcVoltageV:        volt,
		Vendor:            "vendor",
		Model:             "model",
		FirmwareVersion:   "firmware",
		MeterInterval:     durationpb.New(interval),
		CsmsRootCa:        "root",
		Certificate:       "certificate",
		CertificateKey:    "key",
		OrganizationName:  "owner",
		CountryName:       "ES",
	}

	if !proto.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestMountSpec_quotesAComma(t *testing.T) {
	t.Parallel()

	const want = `type=bind,"source=/tmp/a,b",target=/x`
	if got := mountSpec("/tmp/a,b", "/x"); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// Only the container of a DC charger can change its own network.
func TestRunArgs_dc(t *testing.T) {
	t.Parallel()

	cfg := validConfig()
	if slices.Contains(runArgs(cfg), "NET_ADMIN") {
		t.Error("an AC charger can change its network")
	}

	cfg.Profile.DCPowerW = watt
	if !slices.Contains(runArgs(cfg), "NET_ADMIN") {
		t.Error("a DC charger cannot change its network")
	}
}
