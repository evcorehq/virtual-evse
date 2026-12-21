//go:build unix && !functional && !integration

// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"testing"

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
