//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package vevseapi_test //nolint:testableexamples // it needs a server

import (
	"context"
	"fmt"

	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// evse is the EVSE that the car uses.
const evse = 1

// Drive one charging session on station cp001 of a "vevse serve" that runs on
// this host.
func Example() {
	conn, err := grpc.NewClient("127.0.0.1:50051",
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		fmt.Println(err)

		return
	}

	defer func() { _ = conn.Close() }()

	ctx := context.Background()
	stations := vevseapi.NewStationServiceClient(conn)

	_, err = stations.PlugIn(ctx, &vevseapi.PlugInRequest{
		StationId: "cp001", Evse: evse,
	})
	if err != nil {
		fmt.Println(err)

		return
	}

	_, err = stations.Unplug(ctx, &vevseapi.UnplugRequest{
		StationId: "cp001", Evse: evse,
	})
	if err != nil {
		fmt.Println(err)

		return
	}
}
