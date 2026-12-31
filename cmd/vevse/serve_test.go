//go:build unix && !functional && !integration

// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/container"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/server"
	"github.com/evcorehq/virtual-evse/station"
)

func TestStationDir_refusesDotNames(t *testing.T) {
	t.Parallel()

	for _, id := range []string{"", ".", ".."} {
		_, err := stationDir("/var/lib/vevse", id)
		if !errors.Is(err, station.ErrInvalidConfig) {
			t.Errorf("station id %q: got %v, want ErrInvalidConfig", id, err)
		}
	}
}

func TestStationDir_joinsTheID(t *testing.T) {
	t.Parallel()

	dir, err := stationDir("/var/lib/vevse/", "cp.001")
	if err != nil {
		t.Fatalf("stationDir: %v", err)
	}

	const want = "/var/lib/vevse/cp.001"
	if dir != want {
		t.Errorf("got %q, want %q", dir, want)
	}
}

func testFlags(backendName string) *serveFlags {
	return &serveFlags{
		grpc: "", dataDir: "/var/lib/vevse", prefix: "", broker: "",
		backend: backendName, image: imageOf(""),
	}
}

func TestNewStation_unknownBackend(t *testing.T) {
	t.Parallel()

	_, err := testFlags("podman").newStation()
	if !errors.Is(err, errUsage) {
		t.Errorf("got %v, want errUsage", err)
	}
}

// newWithLocalCSMS builds a station whose CSMS listens on localhost.
func newWithLocalCSMS(t *testing.T, backendName string) error {
	t.Helper()

	const (
		oneEVSE = 1
		maxA    = 32
		carA    = 16
		none    = 0
	)

	newStation, err := testFlags(backendName).newStation()
	if err != nil {
		t.Fatal(err)
	}

	_, err = newStation(server.Setup{
		Relay: false,
		Profile: profile.Profile{
			OCPPVersion:       profile.OCPP16,
			StationID:         "cp001",
			CSMSURL:           "ws://localhost:9000/",
			SecurityProfile:   profile.SecurityProfileNone,
			BasicAuthPassword: "",
			EVSEs:             oneEVSE,
			ConnectorType:     "cType2",
			MaxCurrentA:       maxA,
			Phases:            profile.ThreePhases,
			DCPowerW:          none,
			DCVoltageV:        none,
			Vendor:            "evcore",
			Model:             "virtual-evse",
			FirmwareVersion:   "0.1",
			MeterInterval:     none,
			CSMSRootCA:        "",
			Certificate:       "",
			CertificateKey:    "",
			OrganizationName:  "",
			CountryName:       "",
		}, Demand: carsim.Demand{CurrentA: carA, Phases: carsim.ThreePhases},
		Folder: "",
	})

	return err
}

func TestNewStation_backends(t *testing.T) {
	t.Parallel()

	err := newWithLocalCSMS(t, backendProcess)
	if err != nil {
		t.Errorf("process: %v", err)
	}

	err = newWithLocalCSMS(t, backendDocker)
	if !errors.Is(err, container.ErrLoopbackCSMS) {
		t.Errorf("docker: got %v, want ErrLoopbackCSMS", err)
	}
}

// A station that hangs leaves time to remove its container. The end of the
// command does not end the clean-up.
func TestCleanUp_afterAStationThatHangs(t *testing.T) {
	t.Parallel()

	hang := func(ctx context.Context) error {
		<-ctx.Done()

		return ctx.Err()
	}
	sweep := func(ctx context.Context) error {
		if ctx.Err() != nil {
			t.Errorf("sweep: %v", ctx.Err())
		}

		return errUsage
	}

	synctest.Test(t, func(t *testing.T) {
		ended, cancel := context.WithCancel(t.Context())
		cancel()

		err := cleanUp(ended, hang, sweep)
		if !errors.Is(err, context.DeadlineExceeded) ||
			!errors.Is(err, errUsage) {
			t.Errorf("got %v, want both errors", err)
		}
	})
}
