//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package machine_test

import (
	"fmt"

	"github.com/evcorehq/virtual-evse/machine"
)

// A laptop with 4 CPUs, a fourth of them busy, and 8 GB of free memory.
func ExampleLoad_Safe() {
	const (
		cpus     = 4
		aFourth  = 0.25
		gigabyte = 1 << 30
		memory   = 16 * gigabyte
		free     = 8 * gigabyte
	)

	load := machine.Load{
		CPUs: cpus, CPU: aFourth, Memory: memory, Free: free,
	}

	fmt.Println(load.Safe(), "stations")
	fmt.Println("busy:", load.IsBusy())
	// Output:
	// 60 stations
	// busy: false
}
