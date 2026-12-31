// SPDX-License-Identifier: MIT

package tui

import (
	"context"
	"errors"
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
	// stations are all stations of the server.
	stations []*vevseapi.StationInfo
	// machine tells what the machine can take, while no fleet runs.
	machine *vevseapi.GetMachineResponse
	// now is for the list of actions, while it is open.
	now conditions
	err error
}

// doneMsg tells how a call of the user ended.
type doneMsg struct {
	// text says what was asked.
	text string
	// lines are an answer to show in a window, or nil.
	lines []string
	err   error
}

func tick() tea.Cmd {
	return tea.Tick(pollEvery, func(time.Time) tea.Msg { return tickMsg{} })
}

// look asks for the state of the fleet.
func (m *Model) look() tea.Cmd {
	stationID := ""
	if m.side == actionsPane {
		stationID = m.selected
	}

	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(m.ctx, pollLimit)
		defer cancel()

		now, err := m.cfg.Fleets.GetFleet(ctx, &vevseapi.GetFleetRequest{})

		list, listErr := m.cfg.Stations.ListStations(ctx,
			&vevseapi.ListStationsRequest{})
		err = worst(err, listErr)

		msg := fleetMsg{
			fleet: now.GetFleet(), stations: list.GetStations(),
			machine: nil, now: conditions{
				stationID: "", faults: nil, network: nil,
			}, err: err,
		}
		if stationID != "" {
			msg.now = m.askConditions(ctx, stationID)
		}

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
	return m.query(text, func(ctx context.Context) ([]string, error) {
		return nil, run(ctx)
	})
}

// query runs a call of the user and shows the answer in a window.
func (m *Model) query(
	text string, run func(context.Context) ([]string, error),
) tea.Cmd {
	m.notice = notice{text: text + "…", failed: false}

	return func() tea.Msg {
		lines, err := run(m.ctx)

		return doneMsg{text: text, lines: lines, err: err}
	}
}

// start starts a fleet.
func (m *Model) start(plan *vevseapi.StartFleetRequest) tea.Cmd {
	return m.call("start the fleet", func(ctx context.Context) error {
		_, err := m.cfg.Fleets.StartFleet(ctx, plan)

		return err //nolint:wrapcheck // reason reads the gRPC status
	})
}

// stop stops the fleet and shows its summary.
func (m *Model) stop() tea.Cmd {
	return m.query("stop the fleet",
		func(ctx context.Context) ([]string, error) {
			last, err := m.cfg.Fleets.StopFleet(ctx,
				&vevseapi.StopFleetRequest{})
			if err != nil {
				return nil, err //nolint:wrapcheck // see reason
			}

			return linesOf(m.cfg.Summary(last.GetFleet())), nil
		})
}

// askMachine shows the load of the machine.
func (m *Model) askMachine() tea.Cmd {
	return m.query("load of the machine",
		func(ctx context.Context) ([]string, error) {
			now, err := m.cfg.Fleets.GetMachine(ctx,
				&vevseapi.GetMachineRequest{})
			if err != nil {
				return nil, err //nolint:wrapcheck // see reason
			}

			return []string{canTake(now), sizeText(now.GetMachine())}, nil
		})
}

// isNoFleet tells if the server answered that no fleet runs.
func isNoFleet(err error) bool {
	return status.Code(err) == codes.NotFound
}

// worst returns the error of the list of stations when only that call got no
// answer.
func worst(fleetErr, listErr error) error {
	if isLost(listErr) && !isLost(fleetErr) {
		return listErr
	}

	return fleetErr
}

// isLost tells that the server gave no answer. Without a fleet there is one,
// and an older server does not know every call.
func isLost(err error) bool {
	return err != nil && !isNoFleet(err) &&
		status.Code(err) != codes.Unimplemented
}

// reason returns an error without the words of gRPC around it.
func reason(err error) string {
	// A script wraps the error of the server.
	var known interface{ GRPCStatus() *status.Status }
	if errors.As(err, &known) {
		return clean(known.GRPCStatus().Message())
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
