//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package script_test

import (
	"fmt"
	"strings"

	"github.com/evcorehq/virtual-evse/script"
)

// Read the script of one charging session. An error names the line.
// [script.Script.Run] then runs it on a station.
func ExampleParse() {
	session, err := script.Parse(strings.NewReader(`# a short visit
plug-in
token AABBCCDD
wait-for ChargingStarted 60s
wait 9m
unplug
`))
	if err != nil {
		fmt.Println(err)

		return
	}

	for _, step := range session {
		fmt.Println(step.Line, step)
	}

	_, err = script.Parse(strings.NewReader("plug-in\nfly away\n"))
	fmt.Println(err)
	// Output:
	// 2 plug-in
	// 3 token AABBCCDD
	// 4 wait-for ChargingStarted 1m0s
	// 5 wait 9m0s
	// 6 unplug
	// line 2: invalid script: unknown action "fly"
}
