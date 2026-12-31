//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package charger_test

import (
	"fmt"

	"github.com/evcorehq/virtual-evse/charger"
)

func ExampleFind() {
	kind, err := charger.Find("home-7kw")
	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(kind.About)
	fmt.Println(kind.ConnectorType, kind.MaxCurrentA, "A", kind.Phases, "phase")
	fmt.Println(kind.PowerW(), "W")
	// Output:
	// Wall box at home, one phase
	// cType2 32 A 1 phase
	// 7360 W
}
