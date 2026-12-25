//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package fleet_test

import (
	"fmt"

	"github.com/evcorehq/virtual-evse/fleet"
)

// The CSMS must know the stations and cards of a fleet before it starts.
func ExampleIdentities() {
	const (
		count = 100
		first = 0
		last  = count - 1
	)

	identities := fleet.Identities("cp", count)

	fmt.Println(identities[first].StationID, identities[first].Card)
	fmt.Println(identities[last].StationID, identities[last].Card)

	// Output:
	// cp001 EC000001
	// cp100 EC000064
}
