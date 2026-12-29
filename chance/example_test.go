//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package chance_test

import (
	"fmt"
	"strings"

	"github.com/evcorehq/virtual-evse/chance"
)

// The same seed, station and session always give the same events.
func ExampleTable_Draw() {
	table, err := chance.Parse(strings.NewReader(`
		30%  wrong-card
		100% car-pause
		50%  unplug-early
	`))
	if err != nil {
		fmt.Println(err)

		return
	}

	const (
		seed     = 7
		station  = 1
		first    = 1
		sessions = 3
		percent  = 100
	)

	for session := first; session <= sessions; session++ {
		fmt.Printf("session %d:", session)

		for _, event := range table.Draw(seed, station, session) {
			fmt.Printf(" %s at %.0f%%", event.Kind, event.At*percent)
		}

		fmt.Println()
	}

	// Output:
	// session 1: car-pause at 83%
	// session 2: car-pause at 66% unplug-early at 75%
	// session 3: wrong-card at 0% car-pause at 24% unplug-early at 64%
}

// A choice with a share of 75 comes up in three of four sessions on average.
func ExampleShare() {
	const (
		seed     = 7
		station  = 1
		first    = 1
		sessions = 6
		most     = 75
		rest     = 25
	)

	shares := []int{most, rest}

	for session := first; session <= sessions; session++ {
		fmt.Print(chance.Share(seed, station, session, shares), " ")
	}

	// Output:
	// 0 0 0 1 0 1
}
