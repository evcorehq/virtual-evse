//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package container_test

import (
	"context"
	"fmt"
	"strings"

	"github.com/evcorehq/virtual-evse/container"
)

// Remove the containers that a server left behind. A program passes
// [container.Exec] as the Runner. This one prints each docker command.
func ExampleSweep() {
	run := func(
		_ context.Context, name string, args ...string,
	) (string, error) {
		fmt.Println(name, strings.Join(args, " "))

		return "0123abcd\n", nil
	}

	err := container.Sweep(context.Background(), run, "/var/lib/vevse")
	if err != nil {
		fmt.Println(err)

		return
	}
	// Output:
	// docker ps --all --quiet --filter label=dev.evcore.vevse.data-dir=/var/lib/vevse
	// docker rm --force 0123abcd
}
