//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package machine_test

import (
	"fmt"

	"github.com/evcorehq/virtual-evse/machine"
)

// A laptop with 4 CPUs, a fourth of them busy, and 8 GB of free memory.
func ExampleLoad_Safe() {
	const aFourth = 0.25

	load := machine.Load{
		CPUs: cpus, CPU: aFourth, Memory: memory, Free: memory / two,
	}

	fmt.Println(load.Safe(), "stations")
	fmt.Println("busy:", load.IsBusy())
	// Output:
	// 60 stations
	// busy: false
}
