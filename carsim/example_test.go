//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package carsim_test

import (
	"fmt"

	"github.com/evcorehq/virtual-evse/carsim"
)

func ExamplePlugIn() {
	const connectorID, ampere = 1, 16

	cmd, err := carsim.PlugIn(connectorID, carsim.Demand{
		CurrentA: ampere,
		Phases:   carsim.ThreePhases,
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(cmd.Topic)
	fmt.Println(cmd.Payload)
	// Output:
	// everest_external/nodered/1/carsim/cmd/execute_charging_session
	// iec_wait_pwr_ready;draw_power_regulated 16,3;sleep 36000
}

func ExampleSetDemand() {
	const connectorID, ampere = 2, 6.5

	cmd, err := carsim.SetDemand(connectorID, carsim.Demand{
		CurrentA: ampere,
		Phases:   carsim.SinglePhase,
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(cmd.Topic)
	fmt.Println(cmd.Payload)
	// Output:
	// everest_external/nodered/2/carsim/cmd/modify_charging_session
	// draw_power_regulated 6.5,1;sleep 36000
}

func ExamplePause() {
	const connectorID = 1

	cmd := carsim.Pause(connectorID)

	fmt.Println(cmd.Topic)
	fmt.Println(cmd.Payload)
	// Output:
	// everest_external/nodered/1/carsim/cmd/modify_charging_session
	// pause;sleep 36000
}

func ExampleUnplug() {
	const connectorID = 1

	cmd := carsim.Unplug(connectorID)

	fmt.Println(cmd.Topic)
	fmt.Println(cmd.Payload)
	// Output:
	// everest_external/nodered/1/carsim/cmd/modify_charging_session
	// unplug
}
