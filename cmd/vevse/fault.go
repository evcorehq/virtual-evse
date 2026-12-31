// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"fmt"

	"github.com/evcorehq/virtual-evse/fault"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"github.com/spf13/cobra"
)

// The arguments of vevse fault.
const (
	oneName = 1
	nameArg = 0
	noKind  = 0
)

func newFaultCmd(opts *options) *cobra.Command {
	group := newGroup("fault", "Break the hardware of a station",
		"fault gives an EVSE a fault, such as an emergency stop or a cable "+
			"that stays locked. The station reports it to the CSMS. It lasts "+
			"until fault clear or a reboot.")

	group.AddCommand(newFaultRaise(opts), newFaultClear(opts),
		newFaultList(opts), newFaultKinds(opts))

	return group
}

func newFaultRaise(opts *options) *cobra.Command {
	var where target

	cmd := &cobra.Command{
		Use: "raise NAME", Args: cobra.ExactArgs(oneName),
		Short: "Start a fault; vevse fault kinds prints the names",
	}
	where.evseFlags(cmd)

	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		return action(opts, "fault raise", stationOf(&where), func(
			ctx context.Context, client vevseapi.StationServiceClient,
		) error {
			_, err := client.RaiseFault(ctx, &vevseapi.RaiseFaultRequest{
				StationId: where.station,
				Evse:      where.evse,
				Fault:     args[nameArg],
			})

			return err //nolint:wrapcheck // keeps the gRPC status
		})(cmd, args)
	}

	return cmd
}

func newFaultClear(opts *options) *cobra.Command {
	var where target

	cmd := &cobra.Command{
		Use: "clear [NAME]", Args: cobra.MaximumNArgs(oneName),
		Short: "End a fault, or every fault of the EVSE",
	}
	where.evseFlags(cmd)

	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		name := ""
		if len(args) == oneName {
			name = args[nameArg]
		}

		return action(opts, "fault clear", stationOf(&where), func(
			ctx context.Context, client vevseapi.StationServiceClient,
		) error {
			_, err := client.ClearFault(ctx, &vevseapi.ClearFaultRequest{
				StationId: where.station, Evse: where.evse, Fault: name,
			})

			return err //nolint:wrapcheck // keeps the gRPC status
		})(cmd, args)
	}

	return cmd
}

func newFaultList(opts *options) *cobra.Command {
	var where target

	cmd := &cobra.Command{
		Use: cmdList, Args: cobra.NoArgs,
		Short: "List the faults that a station has now",
	}
	where.stationFlag(cmd)

	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		client, closeConn, err := opts.client(cmd.Context())
		if err != nil {
			return err
		}
		defer closeConn()

		got, err := client.ListFaults(cmd.Context(),
			&vevseapi.ListFaultsRequest{StationId: where.station})
		if err != nil {
			return err //nolint:wrapcheck // keeps the gRPC status
		}

		lines := []string{"EVSE\tFAULT"}
		for _, one := range got.GetFaults() {
			lines = append(lines,
				fmt.Sprintf("%d\t%s", one.GetEvse(), one.GetFault()))
		}

		return opts.printProto(got, table(lines))
	}

	return cmd
}

// faultKind is a fault as JSON.
//
//nolint:tagliatelle // as the names of the .proto file
type faultKind struct {
	Fault         fault.Fault `json:"fault"`
	About         string      `json:"about"`
	StopsCharging bool        `json:"stops_charging"`
}

func newFaultKinds(opts *options) *cobra.Command {
	return &cobra.Command{
		Use: "kinds", Args: cobra.NoArgs,
		Short: "List the names of the faults, and what happens",
		RunE: func(*cobra.Command, []string) error {
			all := fault.All()
			lines := make([]string, noKind, len(all)+header)
			lines = append(lines, "FAULT\tWHAT HAPPENS")
			kinds := make([]faultKind, noKind, len(all))

			for _, one := range all {
				lines = append(lines, string(one)+"\t"+one.About())
				kinds = append(kinds, faultKind{
					Fault: one, About: one.About(),
					StopsCharging: one.StopsCharging(),
				})
			}

			return opts.print(table(lines), kinds)
		},
	}
}
