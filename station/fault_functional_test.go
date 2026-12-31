//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package station_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/evcorehq/virtual-evse/fault"
	"github.com/evcorehq/virtual-evse/station"
)

// faultsSent returns what the station told EVerest about a kind of fault.
func faultsSent(bus *fakeBus, name string) []string {
	var sent []string

	for _, msg := range bus.messages() {
		if strings.Contains(string(msg.Payload), name) {
			sent = append(sent, string(msg.Payload))
		}
	}

	return sent
}

func TestFaults(t *testing.T) {
	t.Parallel()

	vevse, _, bus := started(t)

	// The second one of the same kind changes nothing.
	err := errors.Join(
		vevse.RaiseFault(evse2, fault.LockStuck),
		vevse.RaiseFault(evse1, fault.EmergencyStop),
		vevse.RaiseFault(evse1, fault.EmergencyStop),
		vevse.RaiseFault(evse1, fault.Tilt),
		vevse.ClearFault(evse1, fault.Water),
	)
	if err != nil {
		t.Fatal(err)
	}

	want := []station.FaultAt{
		{EVSE: evse1, Fault: fault.EmergencyStop},
		{EVSE: evse1, Fault: fault.Tilt},
		{EVSE: evse2, Fault: fault.LockStuck},
	}

	got, err := vevse.Faults()
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v, %v, want %v", got, err, want)
	}

	err = vevse.ClearFault(evse1, "") // every fault of this EVSE
	if err != nil {
		t.Fatal(err)
	}

	got, err = vevse.Faults()
	if err != nil || !slices.Equal(got, want[two:]) {
		t.Errorf("after the clear: got %v, %v, want %v", got, err, want[two:])
	}

	sent := faultsSent(bus, "MREC8EmergencyStop")
	if !slices.Equal(sent, []string{
		`{"raise":"true","error_type":"MREC8EmergencyStop"}`,
		`{"raise":"false","error_type":"MREC8EmergencyStop"}`,
	}) {
		t.Errorf("sent %q", sent)
	}
}

func TestFaults_errors(t *testing.T) {
	t.Parallel()

	vevse, _, _ := started(t)

	err := vevse.RaiseFault(noSuchEVSE, fault.Tilt)
	if !errors.Is(err, station.ErrNoEVSE) {
		t.Errorf("EVSE: got %v", err)
	}

	// Only ClearFault takes no name.
	for _, name := range []fault.Fault{"rust", ""} {
		err = vevse.RaiseFault(evse1, name)
		if !errors.Is(err, fault.ErrUnknown) {
			t.Errorf("fault %q: got %v", name, err)
		}
	}
}

func TestFaults_stopped(t *testing.T) {
	t.Parallel()

	vevse, _, _ := started(t)

	err := vevse.Stop(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	_, err = vevse.Faults()
	for name, err := range map[string]error{
		"list": err, "raise": vevse.RaiseFault(evse1, fault.Tilt),
		"clear": vevse.ClearFault(evse1, ""),
	} {
		if !errors.Is(err, station.ErrNotRunning) {
			t.Errorf("%s: got %v, want ErrNotRunning", name, err)
		}
	}
}
