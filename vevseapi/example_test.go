//go:build !functional && !integration

// SPDX-License-Identifier: MIT

package vevseapi_test //nolint:testableexamples // it needs a server

import (
	"context"
	"fmt"
	"time"

	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const (
	station = "cp001"
	// evse is the EVSE that the car uses.
	evse = 1
)

// Drive one charging session on station cp001 of a "vevse serve" that runs on
// this host: plug in, show a card, wait until the car charges, and unplug. The
// CSMS of the station has to accept the card.
func Example() {
	conn, err := grpc.NewClient("127.0.0.1:50051",
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		fmt.Println(err)

		return
	}

	defer func() { _ = conn.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	err = charge(ctx, vevseapi.NewStationServiceClient(conn))
	if err != nil {
		fmt.Println(err)
	}
}

func charge(ctx context.Context, stations vevseapi.StationServiceClient) error {
	events, err := stations.WatchEvents(ctx, &vevseapi.WatchEventsRequest{
		StationId: station,
	})
	if err != nil {
		return fmt.Errorf("watch events: %w", err)
	}

	// The server sends the header once it watches, so no event is lost.
	_, err = events.Header()
	if err != nil {
		return fmt.Errorf("wait for the server: %w", err)
	}

	_, err = stations.PlugIn(ctx, &vevseapi.PlugInRequest{
		StationId: station, Evse: evse,
	})
	if err != nil {
		return fmt.Errorf("plug in: %w", err)
	}

	_, err = stations.PresentToken(ctx, &vevseapi.PresentTokenRequest{
		StationId: station, Evse: evse,
		Token: &vevseapi.Token{Value: "AABBCCDD", Type: "ISO14443"},
	})
	if err != nil {
		return fmt.Errorf("show the card: %w", err)
	}

	var event *vevseapi.WatchEventsResponse

	for event.GetName() != "ChargingStarted" {
		event, err = events.Recv()
		if err != nil {
			return fmt.Errorf("wait for the car: %w", err)
		}
	}

	_, err = stations.Unplug(ctx, &vevseapi.UnplugRequest{
		StationId: station, Evse: evse,
	})
	if err != nil {
		return fmt.Errorf("unplug: %w", err)
	}

	return nil
}
