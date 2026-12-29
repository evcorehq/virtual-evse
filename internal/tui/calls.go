// SPDX-License-Identifier: MIT

package tui

import (
	"context"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/evcorehq/virtual-evse/pace"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	// pollEvery is the time between two looks at the fleet.
	pollEvery = time.Second
	// pollLimit is how long one look may take.
	pollLimit = 5 * time.Second
)

// tickMsg asks for the next look at the fleet.
type tickMsg struct{}

// fleetMsg holds the state of the fleet, or the reason why there is none.
type fleetMsg struct {
	fleet *vevseapi.Fleet
	// machine tells what the machine can take, while no fleet runs.
	machine *vevseapi.GetMachineResponse
	err     error
}

// doneMsg tells how a call of the user ended.
type doneMsg struct {
	// text says what was asked.
	text string
	err  error
}

func tick() tea.Cmd {
	return tea.Tick(pollEvery, func(time.Time) tea.Msg { return tickMsg{} })
}

// look asks for the state of the fleet.
func (m *Model) look() tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, pollLimit)
		defer cancel()

		now, err := m.cfg.Fleets.GetFleet(ctx, &vevseapi.GetFleetRequest{})

		msg := fleetMsg{fleet: now.GetFleet(), machine: nil, err: err}
		if isNoFleet(err) {
			// A server that does not measure has no such line.
			msg.machine, _ = m.cfg.Fleets.GetMachine(ctx,
				&vevseapi.GetMachineRequest{})
		}

		return msg
	}
}

// call runs a call of the user and tells how it ended.
func (m *Model) call(text string, run func(context.Context) error) tea.Cmd {
	m.notice = notice{text: text + "…", failed: false}

	return func() tea.Msg {
		return doneMsg{text: text, err: run(m.ctx)}
	}
}

// do does an action by hand on stations, or on all of them without any.
func (m *Model) do(action, whom string, stationIDs []string) tea.Cmd {
	return m.call(action+" on "+whom, func(ctx context.Context) error {
		_, err := m.cfg.Fleets.DoAction(ctx, &vevseapi.DoActionRequest{
			StationIds: stationIDs, Action: action,
		})

		return err //nolint:wrapcheck // reason reads the gRPC status
	})
}

// start starts a fleet.
func (m *Model) start(plan *vevseapi.StartFleetRequest) tea.Cmd {
	return m.call("start the fleet", func(ctx context.Context) error {
		_, err := m.cfg.Fleets.StartFleet(ctx, plan)

		return err //nolint:wrapcheck // reason reads the gRPC status
	})
}

// stop stops the fleet.
func (m *Model) stop() tea.Cmd {
	return m.call("stop the fleet", func(ctx context.Context) error {
		_, err := m.cfg.Fleets.StopFleet(ctx, &vevseapi.StopFleetRequest{})

		return err //nolint:wrapcheck // reason reads the gRPC status
	})
}

// isNoFleet tells if the server answered that no fleet runs.
func isNoFleet(err error) bool {
	return status.Code(err) == codes.NotFound
}

// reason returns an error without the words of gRPC around it.
func reason(err error) string {
	known, isStatus := status.FromError(err)
	if isStatus {
		return clean(known.Message())
	}

	return clean(err.Error())
}

// setSpeed asks the server for a speed. The server knows the limits. The
// next key counts from this speed, also before the server has answered, unless
// the server refuses it.
func (m *Model) setSpeed(speed int32) tea.Cmd {
	if speed >= pace.MinSpeed && speed <= pace.MaxSpeed {
		m.fleet.Speed = speed
	}

	return m.call(fmt.Sprintf("speed %dx", speed),
		func(ctx context.Context) error {
			_, err := m.cfg.Fleets.SetFleetSpeed(ctx,
				&vevseapi.SetFleetSpeedRequest{Speed: speed})

			return err //nolint:wrapcheck // reason reads the gRPC status
		})
}
