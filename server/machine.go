// SPDX-License-Identifier: MIT

package server

import (
	"context"

	"github.com/evcorehq/virtual-evse/fleet"
	"github.com/evcorehq/virtual-evse/machine"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	unsetCount = 0
	oneStation = 1
)

// GetMachine returns the load of the machine and the number of stations
// that it can take.
func (s *Server) GetMachine(
	ctx context.Context,
	_ *vevseapi.GetMachineRequest,
) (*vevseapi.GetMachineResponse, error) {
	if s.machine == nil {
		return nil, status.Error( //nolint:wrapcheck // the status
			codes.FailedPrecondition, "this server does not measure its load")
	}

	load, err := s.machine(ctx)
	if err != nil {
		return nil, statusOf(err)
	}

	return &vevseapi.GetMachineResponse{
		Machine:      machineOf(load),
		SafeStations: number(min(load.Safe(), fleet.MaxCount)),
	}, nil
}

// limit returns the number of stations of a new fleet: the wanted one, or
// the safe one when none is given. Without force it refuses more than the
// safe number.
func (s *Server) limit(
	ctx context.Context,
	req *vevseapi.StartFleetRequest,
) (int, error) {
	wanted := int(req.GetCount())

	if s.machine == nil && wanted == unsetCount {
		return oneStation, nil
	}

	if s.machine == nil || req.GetForce() && wanted != unsetCount {
		return wanted, nil
	}

	load, err := s.machine(ctx)
	if err != nil {
		return wanted, statusOf(err)
	}

	return within(wanted, min(load.Safe(), fleet.MaxCount))
}

// within returns the wanted number of stations, or the safe one when none
// is wanted. A plan with too many for any machine fails later.
func within(wanted, safe int) (int, error) {
	switch {
	case safe < oneStation:
		return wanted, status.Error( //nolint:wrapcheck // the status
			codes.FailedPrecondition, "the machine has no room for a station")
	case wanted == unsetCount:
		return safe, nil
	case wanted > safe && wanted <= fleet.MaxCount:
		return wanted, status.Errorf(codes.FailedPrecondition,
			"%d stations are more than the %d that this machine can take; "+
				"take fewer, or force it", wanted, safe)
	default:
		return wanted, nil
	}
}

// stopMember stops a station that the guard of the fleet gave up.
func (s *Server) stopMember(ctx context.Context, stationID string) {
	run, err := s.currentFleet()
	if err != nil {
		return // StopAll stops every station
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopLimit)
	defer cancel()

	members, _ := s.takeStations(run, []string{stationID})
	_ = s.stopEach(ctx, members) // StopFleet and StopAll remove what is left
}

// machineOf returns the load for the API, or nothing when nobody measured.
func machineOf(load machine.Load) *vevseapi.Machine {
	if load.CPUs == unsetCount {
		return nil
	}

	return &vevseapi.Machine{
		Cpus: number(load.CPUs), CpuPercent: number(load.Percent()),
		MemoryBytes: load.Memory, FreeBytes: load.Free, Busy: load.IsBusy(),
	}
}
