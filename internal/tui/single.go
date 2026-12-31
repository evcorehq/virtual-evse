// SPDX-License-Identifier: MIT

package tui

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"sync"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/evcorehq/virtual-evse/internal/remote"
	"github.com/evcorehq/virtual-evse/pace"
	"github.com/evcorehq/virtual-evse/script"
	"github.com/evcorehq/virtual-evse/vevseapi"
)

const firstEVSE = 1

// all returns the stations of the fleet, and then those outside it.
func (m *Model) all() []*vevseapi.FleetStation {
	return slices.Concat(m.fleet.GetStations(), m.singles)
}

// isEmpty tells that no station runs.
func (m *Model) isEmpty() bool { return len(m.all()) == none }

// setSingles takes the stations of the server. Those that the fleet does not
// have are single ones, also when a fleet that is gone left them.
func (m *Model) setSingles(stations []*vevseapi.StationInfo) {
	inFleet := map[string]bool{}
	for _, one := range m.fleet.GetStations() {
		inFleet[one.GetStationId()] = true
	}

	m.singles, m.known = nil, map[string]*vevseapi.StationInfo{}

	for _, one := range stations {
		m.known[one.GetStationId()] = one

		if !inFleet[one.GetStationId()] {
			//nolint:exhaustruct_v5 // it has no sessions of a fleet
			m.singles = append(m.singles, &vevseapi.FleetStation{
				StationId: one.GetStationId(), State: one.GetState(),
				OcppVersion: one.GetOcppVersion(),
			})
		}
	}

	// A station can start again with fewer EVSEs.
	maps.DeleteFunc(m.evses, func(stationID string, evse int) bool {
		info := m.known[stationID]

		return info != nil && evse > int(info.GetEvses())
	})

	if m.known[m.started] != nil {
		m.selected, m.started = m.started, ""
	}
}

// isSingle tells that a station is outside the fleet.
func (m *Model) isSingle(stationID string) bool {
	return slices.ContainsFunc(m.singles,
		func(one *vevseapi.FleetStation) bool {
			return one.GetStationId() == stationID
		})
}

// singlePanel tells what a station outside the fleet does.
func (m *Model) singlePanel(
	one *vevseapi.FleetStation, line func(label, value string) string,
) panel {
	info := m.known[one.GetStationId()]

	network := "no relay"
	if info.GetRelay() {
		network = "relay"
	}

	evse := fmt.Sprintf("%d of %d", m.evseOf(one.GetStationId()),
		info.GetEvses())

	return panel{
		title:  clean(one.GetStationId()),
		note:   "OCPP " + clean(one.GetOcppVersion()) + ", " + network,
		border: m.colors.line,
		lines: []string{
			line("State", m.stateText(one)),
			line("EVSE", m.colors.plain.Render(evse)),
			line("Step", m.stepText(one)),
		},
	}
}

// evseOf returns the EVSE that the actions on a station are for.
func (m *Model) evseOf(stationID string) int {
	return max(firstEVSE, m.evses[stationID])
}

// nextEVSE goes to the next EVSE of the selected station.
func (m *Model) nextEVSE() tea.Cmd {
	count := int(m.known[m.selected].GetEvses())
	if count <= firstEVSE {
		return m.refuse("the station has one EVSE")
	}

	m.evses[m.selected] = m.evseOf(m.selected)%count + firstEVSE
	m.notice = notice{
		text:   fmt.Sprintf("EVSE %d of %s", m.evses[m.selected], m.selected),
		failed: false,
	}

	return nil
}

// target is the stations that an action is for.
type target struct {
	// name says which ones, or is empty without any.
	name string
	// fleet are those of the fleet, and singles the others.
	fleet, singles []string
	// evses has the EVSE of each single station.
	evses []int
	// isFleet tells that fleet is the whole fleet, and isAll that the target
	// is every station.
	isFleet, isAll bool
}

// isSame tells whether both are the same stations and EVSEs.
func (t *target) isSame(other target) bool {
	return slices.Equal(t.fleet, other.fleet) &&
		slices.Equal(t.singles, other.singles) &&
		slices.Equal(t.evses, other.evses)
}

// isMeant tells that a station is marked, or selected while none is marked.
func (m *Model) isMeant(stationID string) bool {
	if len(m.marked) == none {
		return stationID == m.selected
	}

	return m.marked[stationID]
}

// meant returns the marked stations, or the selected one, without a name.
func (m *Model) meant() target {
	made := target{
		name: "", fleet: nil, singles: nil, evses: nil,
		isFleet: false, isAll: false,
	}

	for _, one := range m.all() {
		stationID := one.GetStationId()

		switch {
		case !m.isMeant(stationID):
		case m.isSingle(stationID):
			made.singles = append(made.singles, stationID)
			made.evses = append(made.evses, m.evseOf(stationID))
		default:
			made.fleet = append(made.fleet, stationID)
		}
	}

	return made
}

// target returns the marked stations, or the selected one, with a name.
func (m *Model) target() target {
	made := m.meant()

	switch {
	case len(made.fleet)+len(made.singles) == none:
		// The selected station can be gone, while the user types.
		return made
	case len(m.marked) == none:
		made.name = m.selected

		return made
	default:
	}

	made.name = plural(len(m.marked), "station")
	made.isAll = len(m.marked) == len(m.all())
	made.isFleet = len(made.fleet) > none &&
		len(made.fleet) == len(m.fleet.GetStations())

	if made.isAll {
		made.name = "all stations"
	}

	return made
}

// do does an action by hand. A station of the fleet uses its own card, and the
// server knows which of them are up.
func (m *Model) do(step script.Step, whom target) tea.Cmd {
	return m.call(step.String()+" on "+whom.name, m.calling(step, whom))
}

// calling returns the call that does a step on the target.
func (m *Model) calling(
	step script.Step, whom target,
) func(context.Context) error {
	alone := step
	if step.Action == script.Token && step.Token == "" {
		alone = m.token
	}

	calls := make([]func(context.Context) error, none, len(whom.singles)+1)
	if len(whom.fleet) > none {
		calls = append(calls, m.onFleet(step, whom))
	}

	for _, stationID := range whom.singles {
		calls = append(calls, m.onSingle(alone, stationID))
	}

	return together(calls)
}

// onFleet returns the call for the stations of the fleet.
func (m *Model) onFleet(
	step script.Step, whom target,
) func(context.Context) error {
	stationIDs := whom.fleet
	if whom.isFleet {
		stationIDs = nil // every station that is up
	}

	return func(ctx context.Context) error {
		_, err := m.cfg.Fleets.DoAction(ctx, &vevseapi.DoActionRequest{
			StationIds: stationIDs, Action: step.String(),
		})

		return err //nolint:wrapcheck // reason reads the gRPC status
	}
}

// onSingle returns the call for a station outside the fleet.
func (m *Model) onSingle(
	step script.Step, stationID string,
) func(context.Context) error {
	run := Run{
		Name: "", Steps: script.Script{step},
		EVSE: m.evseOf(stationID), Card: "", Speed: pace.MinSpeed,
	}

	return func(ctx context.Context) error {
		return run.on(ctx, m.cfg.Stations, stationID, func(script.Step) {})
	}
}

// together runs calls at the same time, and returns the first error in their
// order.
func together(
	calls []func(context.Context) error,
) func(context.Context) error {
	return func(ctx context.Context) error {
		var wait sync.WaitGroup

		errs := make([]error, len(calls))
		for index, call := range calls {
			wait.Go(func() { errs[index] = call(ctx) })
		}

		wait.Wait()

		return cmp.Or(errs...)
	}
}

// noStep returns a step that does nothing.
func noStep() script.Step {
	step, _ := script.ParseStep("") // the error says that it has no action

	return step
}

// hasToken tells whether every station of the target has a card to show. A
// single station has none of its own, so it takes the last one of the user.
func (m *Model) hasToken(step script.Step, whom target) bool {
	if step.Token != "" {
		m.token = step
	}

	return len(whom.singles) == none || m.token.Token != ""
}

// openCommand opens the field for an action on the stations that are the
// target now.
func (m *Model) openCommand() tea.Cmd {
	m.aim = m.target()

	return m.command.Focus()
}

// refuseGone refuses when the field was opened for other stations. The user
// must not reach a station that took the place of one that ended.
func (m *Model) refuseGone() bool {
	now := m.target()

	switch {
	case m.aim.name == "":
		_ = m.refuse("no station is selected")
	case !now.isSame(m.aim):
		_ = m.refuse("not there any more: " + m.aim.name)
	default:
		return false
	}

	return true
}

// askToken opens the field for the action, with the action in it. With a card
// it does then.
func (m *Model) askToken(then func() tea.Cmd) tea.Cmd {
	m.then = then
	m.notice = notice{text: "type the ID of the card", failed: false}
	m.command.SetValue(string(script.Token) + space)
	m.command.CursorEnd()

	return m.openCommand()
}

// openStation opens the form for a single station.
func (m *Model) openStation() tea.Cmd {
	return openForm(m, "New station", "enter starts, esc closes",
		&m.cfg.Station, func(req *vevseapi.StartStationRequest) tea.Cmd {
			stationID := req.GetProfile().GetStationId()
			m.started = stationID

			return m.call("start "+stationID,
				func(ctx context.Context) error {
					_, err := m.cfg.Stations.StartStation(ctx, req)

					return err //nolint:wrapcheck // see reason
				})
		})
}

// openFleet opens the form for a fleet.
func (m *Model) openFleet() tea.Cmd {
	return openForm(m, "New fleet", "enter starts, esc closes",
		&m.cfg.Fleet, m.start)
}

// openCards opens the form that lists what the CSMS must know of a fleet.
func (m *Model) openCards() tea.Cmd {
	return openForm(m, "Stations and cards for the CSMS",
		"enter lists, esc closes", &m.cfg.Cards,
		func(lines []string) tea.Cmd {
			m.openText("Station, card and password", lines)

			return nil
		})
}

// openCA opens the form that writes a test CA.
func (m *Model) openCA() tea.Cmd {
	return openForm(m, "New test CA", "enter writes, esc closes", &m.cfg.CA,
		func(lines []string) tea.Cmd {
			m.openText("Files of the CA", lines)

			return nil
		})
}

// askOff asks before it stops the target.
func (m *Model) askOff() tea.Cmd {
	whom := m.target()
	if whom.name == "" {
		return m.refuse("no station is selected")
	}

	var calls []func(context.Context) error

	for _, stationID := range slices.Concat(whom.fleet, whom.singles) {
		calls = append(calls, func(ctx context.Context) error {
			_, err := m.cfg.Stations.StopStation(ctx,
				&vevseapi.StopStationRequest{StationId: stationID})

			return err //nolint:wrapcheck // reason reads the gRPC status
		})
	}

	m.ask("Stop "+whom.name+"?", func() tea.Cmd {
		return m.call("stop "+whom.name, together(calls))
	})

	return nil
}

// toggleSession shows the session events in place of the messages, or the
// messages again.
func (m *Model) toggleSession() tea.Cmd {
	if m.side == fleetPane {
		m.goTo(stationsPane)
	}

	m.showsSession = !m.showsSession
	m.unfollow()
	m.watched = "" // so that watch opens the other stream

	return nil
}

// Run is a script to run on a station.
type Run struct {
	// Name names the script, such as its path.
	Name  string
	Steps script.Script
	EVSE  int
	// Card is the card of the token steps that name none.
	Card string
	// Speed is that of the wait steps, 1 to 10.
	Speed int
}

// EVSELabel is the label of the field for the EVSE in the form of a script.
const EVSELabel = "evse"

// on runs the script on a station of the server.
func (r *Run) on(
	ctx context.Context, client vevseapi.StationServiceClient,
	stationID string, before func(script.Step),
) error {
	clock, err := pace.New(r.Speed)
	if err != nil {
		return err //nolint:wrapcheck // it names the speed
	}

	//nolint:wrapcheck // reason reads the gRPC status
	return r.Steps.Run(ctx, script.Config{
		Station: remote.New(stationID,
			func() (vevseapi.StationServiceClient, error) {
				return client, nil
			}),
		EVSE: r.EVSE, Card: r.Card, Clock: clock, Before: before,
	})
}

// running is a script that runs on a station.
type running struct {
	stationID, name string
	stop            context.CancelFunc
	// steps brings each step before it runs. It closes at the end, and then
	// err says why the script failed.
	steps chan script.Step
	err   error
	step  script.Step
}

// text returns the step that runs.
func (r *running) text() string {
	return fmt.Sprintf("%s line %d: %s", r.name, r.step.Line, r.step)
}

// stepMsg brings the next step of a script, or its end.
type stepMsg struct {
	from  *running
	step  script.Step
	ended bool
}

// openScript opens the form for a script. While one runs on the station, it
// asks whether to stop that one.
func (m *Model) openScript() tea.Cmd {
	stationID := m.selected
	if stationID == "" {
		return m.refuse("no station is selected")
	}

	if run, isRunning := m.runs[stationID]; isRunning {
		m.ask("Stop "+run.name+" on "+stationID+"?", func() tea.Cmd {
			run.stop()

			return nil
		})

		return nil
	}

	for index := range m.cfg.Script.Fields {
		if m.cfg.Script.Fields[index].Label == EVSELabel {
			m.cfg.Script.Fields[index].Value = strconv.Itoa(
				m.evseOf(stationID))
		}
	}

	return openForm(m, "Run a script on "+stationID,
		"enter runs, esc closes", &m.cfg.Script,
		func(run Run) tea.Cmd { return m.run(stationID, run) })
}

// run runs a script. It ends when the user quits, as vevse run does.
func (m *Model) run(stationID string, run Run) tea.Cmd {
	ctx, cancel := context.WithCancel(m.ctx)
	made := &running{
		stationID: stationID, name: run.Name, stop: cancel,
		steps: make(chan script.Step), err: nil, step: run.Steps[none],
	}
	m.runs[stationID] = made
	m.notice = notice{text: "run " + run.Name + "…", failed: false}

	return func() tea.Msg {
		go func() {
			defer cancel()
			defer close(made.steps)

			made.err = run.on(ctx, m.cfg.Stations, stationID,
				func(step script.Step) {
					select {
					case made.steps <- step:
					case <-ctx.Done():
					}
				})
		}()

		return made.next()
	}
}

// next waits for the next step.
//
//nolint:ireturn // tea.Cmd asks for this signature
func (r *running) next() tea.Msg {
	step, isMore := <-r.steps

	return stepMsg{from: r, step: step, ended: !isMore}
}

// follows shows the step that runs, or how the script ended.
func (m *Model) follows(msg stepMsg) tea.Cmd {
	run := msg.from
	if !msg.ended {
		run.step = msg.step

		return run.next
	}

	delete(m.runs, run.stationID)

	text := run.name + " on " + run.stationID
	if run.err != nil {
		text += fmt.Sprintf(", line %d, %s", run.step.Line, run.step)
	}

	m.setNotice(doneMsg{text: text, lines: nil, err: run.err})

	return nil
}

// Keys returns the keys that do something with a station or the fleet, as the
// menu shows them, with what they do.
func Keys() map[string]string {
	keys := newKeyMap()
	made := map[string]string{}

	for _, one := range []key.Binding{
		keys.station, keys.off, keys.start, keys.fleet, keys.stop,
		keys.faster, keys.slower, keys.command, keys.evse, keys.script,
		keys.session, keys.open, keys.cards, keys.ca,
		keys.machine, keys.status, keys.menu, keys.actions,
	} {
		made[one.Help().Key] = one.Help().Desc
	}

	for _, one := range keys.acts {
		if one.action != script.NetworkDown { // n also starts a fleet
			made[one.Help().Key] = one.Help().Desc
		}
	}

	return made
}
