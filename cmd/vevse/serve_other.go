//go:build !unix

// SPDX-License-Identifier: MIT

package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

// newServe explains that serve needs the process backend, which runs on
// unix only. The client commands work everywhere.
func newServe(*options) *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Run stations and serve the gRPC API (unix only)",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return fmt.Errorf("%w: serve runs on unix only; "+
				"run it in the virtual-evse image", errUsage)
		},
	}
}
