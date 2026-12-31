//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package fault_test

import (
	"fmt"
	"time"

	"github.com/evcorehq/virtual-evse/fault"
)

func ExampleRaise() {
	const evse = 1

	cmd, err := fault.Raise(evse, fault.EmergencyStop, time.Time{})
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(cmd.Topic)
	fmt.Println(string(cmd.Payload))
	// Output:
	// everest_external/nodered/1/carsim/error
	// {"raise":"true","error_type":"MREC8EmergencyStop"}
}

func ExampleFault_About() {
	fmt.Println(fault.LockStuck, "-", fault.LockStuck.About())
	// Output: lock-stuck - the cable stays locked
}
