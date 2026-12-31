// SPDX-License-Identifier: MIT

package server

import (
	"context"

	"github.com/evcorehq/virtual-evse/fault"
	"github.com/evcorehq/virtual-evse/station"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/protobuf/types/known/durationpb"
)

// RaiseFault gives the hardware of the EVSE a fault.
func (s *Server) RaiseFault(
	_ context.Context,
	req *vevseapi.RaiseFaultRequest,
) (*vevseapi.RaiseFaultResponse, error) {
	err := s.call(req.GetStationId(), func(vevse Station) error {
		return vevse.RaiseFault(int(req.GetEvse()),
			fault.Fault(req.GetFault()))
	})

	return &vevseapi.RaiseFaultResponse{}, err
}

// ClearFault ends a fault of the EVSE, or all of them.
func (s *Server) ClearFault(
	_ context.Context,
	req *vevseapi.ClearFaultRequest,
) (*vevseapi.ClearFaultResponse, error) {
	err := s.call(req.GetStationId(), func(vevse Station) error {
		return vevse.ClearFault(int(req.GetEvse()),
			fault.Fault(req.GetFault()))
	})

	return &vevseapi.ClearFaultResponse{}, err
}

// ListFaults returns the faults that the station has now.
func (s *Server) ListFaults(
	_ context.Context,
	req *vevseapi.ListFaultsRequest,
) (*vevseapi.ListFaultsResponse, error) {
	var list []*vevseapi.ActiveFault

	err := s.call(req.GetStationId(), func(vevse Station) error {
		faults, err := vevse.Faults()
		for _, one := range faults {
			list = append(list, &vevseapi.ActiveFault{
				Evse: number(one.EVSE), Fault: string(one.Fault),
			})
		}

		return err //nolint:wrapcheck // call reads it
	})

	return &vevseapi.ListFaultsResponse{Faults: list}, err
}

// DegradeNetwork makes the connection of the station to its CSMS bad.
func (s *Server) DegradeNetwork(
	_ context.Context,
	req *vevseapi.DegradeNetworkRequest,
) (*vevseapi.DegradeNetworkResponse, error) {
	err := s.call(req.GetStationId(), func(vevse Station) error {
		return vevse.DegradeNetwork(station.Network{
			Delay:          req.GetDelay().AsDuration(),
			BytesPerSecond: int(req.GetBytesPerSecond()),
			BreakEvery:     req.GetBreakEvery().AsDuration(),
			IsSilent:       req.GetSilent(),
		})
	})

	return &vevseapi.DegradeNetworkResponse{}, err
}

// GetNetwork returns how the network of the station is now.
func (s *Server) GetNetwork(
	_ context.Context,
	req *vevseapi.GetNetworkRequest,
) (*vevseapi.GetNetworkResponse, error) {
	var state station.NetworkState

	err := s.call(req.GetStationId(), func(vevse Station) error {
		var err error

		state, err = vevse.NetworkState()

		return err //nolint:wrapcheck // call reads it
	})

	return &vevseapi.GetNetworkResponse{
		Down: state.IsDown, Delay: durationpb.New(state.Delay),
		BytesPerSecond: number(state.BytesPerSecond),
		BreakEvery:     durationpb.New(state.BreakEvery),
		Silent:         state.IsSilent,
	}, err
}
