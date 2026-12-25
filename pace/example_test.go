//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package pace_test

import (
	"context"
	"fmt"
	"time"

	"github.com/evcorehq/virtual-evse/pace"
)

// At speed 10 a wait of 100 ms takes 10 ms.
func ExampleClock_Wait() {
	const speed = 10

	clock, err := pace.New(speed)
	if err != nil {
		fmt.Println(err)

		return
	}

	err = clock.Wait(context.Background(), time.Second/speed)
	fmt.Println(clock.Speed(), err)
	// Output: 10 <nil>
}
