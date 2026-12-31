// SPDX-License-Identifier: MIT

package remote

import (
	"context"

	"github.com/evcorehq/virtual-evse/fault"
	"github.com/evcorehq/virtual-evse/station"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/protobuf/types/known/durationpb"
)

// RaiseFault gives the hardware of the EVSE a fault.
func (s *Station) RaiseFault(evse int, kind fault.Fault) error {
	return s.do(func(
		ctx context.Context, client vevseapi.StationServiceClient,
	) error {
		_, err := client.RaiseFault(ctx, &vevseapi.RaiseFaultRequest{
			StationId: s.id, Evse: int32Of(evse), Fault: string(kind),
		})

		return err //nolint:wrapcheck // keeps the gRPC status
	})
}

// ClearFault ends a fault of the EVSE, or all of them when kind is empty.
func (s *Station) ClearFault(evse int, kind fault.Fault) error {
	return s.do(func(
		ctx context.Context, client vevseapi.StationServiceClient,
	) error {
		_, err := client.ClearFault(ctx, &vevseapi.ClearFaultRequest{
			StationId: s.id, Evse: int32Of(evse), Fault: string(kind),
		})

		return err //nolint:wrapcheck // keeps the gRPC status
	})
}

// Faults returns the faults that the station has now.
func (s *Station) Faults() ([]station.FaultAt, error) {
	var faults []station.FaultAt

	err := s.do(func(
		ctx context.Context, client vevseapi.StationServiceClient,
	) error {
		got, err := client.ListFaults(ctx, &vevseapi.ListFaultsRequest{
			StationId: s.id,
		})
		for _, one := range got.GetFaults() {
			faults = append(faults, station.FaultAt{
				EVSE: int(one.GetEvse()), Fault: fault.Fault(one.GetFault()),
			})
		}

		return err //nolint:wrapcheck // keeps the gRPC status
	})

	return faults, err
}

// DegradeNetwork makes the connection to the CSMS bad.
func (s *Station) DegradeNetwork(network station.Network) error {
	err := network.Validate() // before a rate changes to fit the message
	if err != nil {
		return err //nolint:wrapcheck // as the station itself
	}

	return s.do(func(
		ctx context.Context, client vevseapi.StationServiceClient,
	) error {
		_, err := client.DegradeNetwork(ctx, &vevseapi.DegradeNetworkRequest{
			StationId: s.id, Delay: durationpb.New(network.Delay),
			BytesPerSecond: int32Of(network.BytesPerSecond),
			BreakEvery:     durationpb.New(network.BreakEvery),
			Silent:         network.IsSilent,
		})

		return err //nolint:wrapcheck // keeps the gRPC status
	})
}

// NetworkState returns how the network is now.
func (s *Station) NetworkState() (station.NetworkState, error) {
	var state station.NetworkState

	err := s.do(func(
		ctx context.Context, client vevseapi.StationServiceClient,
	) error {
		got, err := client.GetNetwork(ctx, &vevseapi.GetNetworkRequest{
			StationId: s.id,
		})
		state = station.NetworkState{
			Network: station.Network{
				Delay:          got.GetDelay().AsDuration(),
				BytesPerSecond: int(got.GetBytesPerSecond()),
				BreakEvery:     got.GetBreakEvery().AsDuration(),
				IsSilent:       got.GetSilent(),
			},
			IsDown: got.GetDown(),
		}

		return err //nolint:wrapcheck // keeps the gRPC status
	})

	return state, err
}
