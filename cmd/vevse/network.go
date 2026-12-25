// SPDX-License-Identifier: MIT

package main

import (
	"context"

	"github.com/evcorehq/virtual-evse/vevseapi"
	"github.com/spf13/cobra"
)

func newNetworkCmd(opts *options) *cobra.Command {
	network := &cobra.Command{
		Use:   "network",
		Short: "Cut the connection of a station to its CSMS",
		Long: "network works on a station of a fleet, or on one that " +
			"started with --relay.",
	}

	var lost, found target

	down := &cobra.Command{
		Use: "down", Args: cobra.NoArgs,
		Short: "Cut the connection and refuse new ones",
	}
	lost.stationFlag(down)
	down.RunE = action(opts, "network down", stationOf(&lost),
		func(ctx context.Context, client vevseapi.StationServiceClient) error {
			_, err := client.NetworkDown(ctx,
				&vevseapi.NetworkDownRequest{StationId: lost.station})

			return err //nolint:wrapcheck // keeps the gRPC status
		})

	back := &cobra.Command{
		Use: "up", Args: cobra.NoArgs, Short: "Bring the connection back",
	}
	found.stationFlag(back)
	back.RunE = action(opts, "network up", stationOf(&found),
		func(ctx context.Context, client vevseapi.StationServiceClient) error {
			_, err := client.NetworkUp(ctx,
				&vevseapi.NetworkUpRequest{StationId: found.station})

			return err //nolint:wrapcheck // keeps the gRPC status
		})

	network.AddCommand(down, back)

	return network
}
