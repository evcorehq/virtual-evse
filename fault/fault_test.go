//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package fault_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/fault"
)

const evse = 2

func noon() time.Time {
	const day = "2026-12-31T12:00:00Z"

	now, _ := time.Parse(time.RFC3339, day) // it is right

	return now
}

func TestAll(t *testing.T) {
	t.Parallel()

	seen := map[string]fault.Fault{}

	for _, one := range fault.All() {
		cmd, err := fault.Raise(evse, one, noon())
		if err != nil || one.About() == "" || !json.Valid(cmd.Payload) {
			t.Errorf("%s: %q, %s, %v", one, one.About(), cmd.Payload, err)
		}

		text := string(cmd.Payload)
		if seen[text] != "" {
			t.Errorf("%s is the same as %s", one, seen[text])
		}

		seen[text] = one
	}
}

func TestStopsCharging(t *testing.T) {
	t.Parallel()

	for one, want := range map[fault.Fault]bool{
		fault.EmergencyStop: true, fault.LockStuck: true,
		fault.CableWarm: false, fault.HighTemperature: false, "rust": false,
	} {
		if one.StopsCharging() != want {
			t.Errorf("%s: want %t", one, want)
		}
	}
}

func TestRaise_unknown(t *testing.T) {
	t.Parallel()

	_, err := fault.Raise(evse, "rust", noon())
	if !errors.Is(err, fault.ErrUnknown) {
		t.Errorf("got %v", err)
	}

	_, err = fault.Clear(evse, "", noon())
	if !errors.Is(err, fault.ErrUnknown) {
		t.Errorf("without a name: got %v", err)
	}
}

// The board does not raise the faults of its lock, so the message is that of
// the module.
func TestLock(t *testing.T) {
	t.Parallel()

	const (
		topic = "everest/modules/yeti_driver_2/impl/connector_lock/error/" +
			"connector_lock/MREC1ConnectorLockFailure"
		head = `{"data":{"description":"the cable stays locked",` +
			`"message":"Simulated fault event","origin":{` +
			`"implementation_id":"connector_lock","mapping":{"evse":2},` +
			`"module_id":"yeti_driver_2"},"severity":"High","state":`
		tail = `,"sub_type":"","timestamp":"2026-12-31T12:00:00.000Z",` +
			`"type":"connector_lock/MREC1ConnectorLockFailure","uuid":"`
	)

	raised, errRaise := fault.Raise(evse, fault.LockStuck, noon())
	cleared, errClear := fault.Clear(evse, fault.LockStuck, noon())

	err := errors.Join(errRaise, errClear)
	if err != nil {
		t.Fatal(err)
	}

	for want, cmd := range map[string]fault.Command{
		head + `"Active"` + tail:          raised,
		head + `"ClearedByModule"` + tail: cleared,
	} {
		got := string(cmd.Payload)
		if cmd.Topic != topic || len(got) < len(want) ||
			got[:len(want)] != want {
			t.Errorf("got %s %s, want %s", cmd.Topic, got, want)
		}
	}
}
