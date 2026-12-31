// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"strings"
	"time"

	"github.com/evcorehq/virtual-evse/script"
	"github.com/evcorehq/virtual-evse/station"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"github.com/spf13/cobra"
	"google.golang.org/protobuf/types/known/durationpb"
)

func newNetworkCmd(opts *options) *cobra.Command {
	network := newGroup("network",
		"Cut or degrade the connection of a station to its CSMS",
		"network works on a station of a fleet, or on one that started "+
			"with --relay.")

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

	network.AddCommand(down, back, newDegrade(opts), newNetworkStatus(opts))

	return network
}

// noLimit is the default of each flag of degrade: that part stays good.
const noLimit = 0

func newDegrade(opts *options) *cobra.Command {
	var (
		slow              target
		delay, breakEvery time.Duration
		rate              int32
		isSilent          bool
	)

	cmd := &cobra.Command{
		Use: "degrade", Args: cobra.NoArgs,
		Short: "Make the connection slow, unstable or silent",
		Long: "degrade makes the connection bad until network up, in place " +
			"of what it was before. The flags can come together. A silent " +
			"connection stays open and lets nothing through.",
	}
	slow.stationFlag(cmd)

	flags := cmd.Flags()
	flags.DurationVar(&delay, "delay", noLimit,
		"time that each piece of data needs, in each direction, such as 2s")
	flags.Int32Var(&rate, "rate", noLimit,
		"limit of each direction, in bytes per second")
	flags.DurationVar(&breakEvery, "break-every", noLimit,
		"break the connection again and again, on average after this time")
	flags.BoolVar(&isSilent, "silent", false,
		"let nothing through, without an end of the connection")
	cmd.MarkFlagsOneRequired("delay", "rate", "break-every", "silent")

	cmd.RunE = action(opts, "network degrade", stationOf(&slow),
		func(ctx context.Context, client vevseapi.StationServiceClient) error {
			_, err := client.DegradeNetwork(ctx,
				&vevseapi.DegradeNetworkRequest{
					StationId: slow.station, Delay: durationpb.New(delay),
					BytesPerSecond: rate,
					BreakEvery:     durationpb.New(breakEvery),
					Silent:         isSilent,
				})

			return err //nolint:wrapcheck // keeps the gRPC status
		})

	return cmd
}

func newNetworkStatus(opts *options) *cobra.Command {
	var asked target

	cmd := &cobra.Command{
		Use: "status", Args: cobra.NoArgs,
		Short: "Print how the connection is now",
	}
	asked.stationFlag(cmd)

	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		client, closeConn, err := opts.client(cmd.Context())
		if err != nil {
			return err
		}
		defer closeConn()

		state, err := client.GetNetwork(cmd.Context(),
			&vevseapi.GetNetworkRequest{StationId: asked.station})
		if err != nil {
			return err //nolint:wrapcheck // keeps the gRPC status
		}

		return opts.printProto(state, networkText(state))
	}

	return cmd
}

// networkText says how a network is, in the words of a script.
func networkText(state *vevseapi.GetNetworkResponse) string {
	if state.GetDown() {
		return "down"
	}

	network := station.Network{
		Delay:          state.GetDelay().AsDuration(),
		BytesPerSecond: int(state.GetBytesPerSecond()),
		BreakEvery:     state.GetBreakEvery().AsDuration(),
		IsSilent:       state.GetSilent(),
	}
	if network.Validate() != nil {
		return "good"
	}

	return strings.Join(script.Problems(network), " ")
}
