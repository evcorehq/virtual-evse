//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package server_test

import (
	"context"
	"errors"
	"testing"

	"github.com/evcorehq/virtual-evse/fleet"
	"github.com/evcorehq/virtual-evse/machine"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/grpc/codes"
)

var errLoad = errors.New("no docker")

const (
	gigabyte = 1 << 30
	memory   = 8 * gigabyte
)

// roomFor returns the load of a machine that can take count stations.
func roomFor(
	count int64,
) func(context.Context) (machine.Load, error) {
	return func(context.Context) (machine.Load, error) {
		const cpus = 64

		return machine.Load{
			CPUs: cpus, CPU: none, Memory: memory,
			Free: gigabyte + count*machine.StationMemory,
		}, nil
	}
}

func TestStartFleet_safeNumber(t *testing.T) {
	t.Parallel()

	const (
		room = 3
		more = 4
	)

	broken := func(context.Context) (machine.Load, error) {
		return machine.Load{}, machine.ErrUnreadable
	}

	for name, test := range map[string]startCase{
		"no number": {roomFor(room), none, false, room, codes.OK},
		"fewer":     {roomFor(room), one, false, one, codes.OK},
		"more": {
			roomFor(room), more, false, none, codes.FailedPrecondition,
		},
		"forced": {roomFor(room), more, true, more, codes.OK},
		"no room": {
			roomFor(none), one, false, none, codes.FailedPrecondition,
		},
		"not measured": {nil, none, false, one, codes.OK},
		"over the most": {
			roomFor(room), fleet.MaxCount + one, false, none,
			codes.InvalidArgument,
		},
		"no answer": {broken, one, false, none, codes.Internal},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test.check(t)
		})
	}
}

// startCase starts a fleet on a machine with a load.
type startCase struct {
	load  func(context.Context) (machine.Load, error)
	count int32
	force bool
	want  int
	code  codes.Code
}

func (c startCase) check(t *testing.T) {
	t.Helper()

	conn, _, _ := dialOn(t, c.load)
	client := vevseapi.NewFleetServiceClient(conn)

	req := fleetPlan()
	req.Count, req.Force = c.count, c.force

	_, err := client.StartFleet(t.Context(), req)
	if codeOf(err) != c.code {
		t.Fatalf("got %v, want %s", err, c.code)
	}

	now, _ := client.GetFleet(t.Context(), // no fleet after an error
		&vevseapi.GetFleetRequest{})
	if got := len(now.GetFleet().GetStations()); got != c.want {
		t.Errorf("%d stations, want %d", got, c.want)
	}
}

func TestGetMachine(t *testing.T) {
	t.Parallel()

	const room = 7

	conn, _, _ := dialOn(t, roomFor(room))

	got, err := vevseapi.NewFleetServiceClient(conn).GetMachine(t.Context(),
		&vevseapi.GetMachineRequest{})
	if err != nil || got.GetSafeStations() != room ||
		got.GetMachine().GetMemoryBytes() != memory {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestGetMachine_errors(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		load func(context.Context) (machine.Load, error)
		want codes.Code
	}{
		"not measured": {nil, codes.FailedPrecondition},
		"no answer": {func(context.Context) (machine.Load, error) {
			return machine.Load{}, errLoad
		}, codes.Internal},
	} {
		conn, _, _ := dialOn(t, test.load)

		_, err := vevseapi.NewFleetServiceClient(conn).GetMachine(
			t.Context(), &vevseapi.GetMachineRequest{})
		if codeOf(err) != test.want {
			t.Errorf("%s: got %v, want %s", name, err, test.want)
		}
	}
}

// The machine runs out of memory while two stations charge.
func TestFleet_guardStopsAStation(t *testing.T) {
	t.Parallel()

	const (
		little = 1
		gone   = "stopped"
	)

	full := make(chan struct{})
	conn, stations, _ := dialOn(t,
		func(ctx context.Context) (machine.Load, error) {
			select {
			case <-full:
			case <-ctx.Done():
			}

			return machine.Load{
				CPUs: one, CPU: none, Memory: gigabyte, Free: little,
			}, nil
		})
	client := vevseapi.NewFleetServiceClient(conn)

	startFleet(t, client, stations)
	awaitFleet(t, client, allCharging)
	close(full)
	awaitFleet(t, client, func(state *vevseapi.Fleet) bool {
		return state.GetStations()[one].GetState() == gone &&
			state.GetMachine().GetBusy() &&
			len(stations.Runtime.Stopped()) == one
	})
}
