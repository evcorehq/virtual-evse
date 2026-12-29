//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package main

import (
	"strings"
	"testing"

	"github.com/evcorehq/virtual-evse/vevseapi"
)

// The last text of a fleet says why each station failed.
func TestLastText(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5 // the rest does not count
	state := &vevseapi.Fleet{Stations: []*vevseapi.FleetStation{
		{StationId: "cp001", OcppVersion: "1.6"},
		{StationId: "cp002", OcppVersion: "2.0.1", Error: "no answer"},
	}}

	const want = "\n\nSTATION  OCPP   LAST ERROR\ncp002    2.0.1  no answer"

	if got := lastText(state); !strings.HasSuffix(got, want) {
		t.Errorf("got %q", got)
	}

	state.Stations = state.GetStations()[:header]
	if got := lastText(state); got != summaryText(state) {
		t.Errorf("without an error: %q", got)
	}
}
