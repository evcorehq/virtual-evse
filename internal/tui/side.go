// SPDX-License-Identifier: MIT

package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"github.com/evcorehq/virtual-evse/fleet"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/protobuf/proto"
)

// stationTitle names the column and the panel of a station.
const stationTitle = "Station"

// The widths of the columns, in cells.
const (
	markWidth   = 3
	idWidth     = 13
	stateWidth  = 11
	numberWidth = 7
	clockWidth  = 8
	// shortWidth is the identity in the Events pane.
	shortWidth = 8
)

// visible returns the stations that pass the filter. The selected one stays
// while the user does not type, also when its state changes: an action must
// not go to another station.
func (m *Model) visible() []*vevseapi.FleetStation {
	return slices.DeleteFunc(m.all(),
		func(one *vevseapi.FleetStation) bool {
			isKept := one.GetStationId() == m.selected && !m.filter.Focused()

			return !isKept && !m.passes(one)
		})
}

// passes says whether a station has the text of the filter in its identity,
// its state or its OCPP version.
func (m *Model) passes(one *vevseapi.FleetStation) bool {
	text := strings.ToLower(m.filter.Value())

	return strings.Contains(strings.ToLower(one.GetStationId()), text) ||
		strings.Contains(one.GetState(), text) ||
		strings.Contains(one.GetOcppVersion(), text)
}

// place returns the row of the selected station, or -1.
func (m *Model) place() int {
	return slices.IndexFunc(m.visible(),
		func(one *vevseapi.FleetStation) bool {
			return one.GetStationId() == m.selected
		})
}

// selectStation selects the station under the cursor of the table.
func (m *Model) selectStation() {
	stations := m.visible()
	m.selected = ""

	row := rowOf(&m.stations, len(stations))
	if row >= none {
		m.selected = stations[row].GetStationId()
	}
}

// selectEvent selects the station of the event under the cursor.
func (m *Model) selectEvent() {
	entries := m.fleet.GetLog()

	row := rowOf(&m.events, len(entries))
	if row < none || entries[row].GetStationId() == "" {
		return // an event of the fleet itself
	}

	m.selected = entries[row].GetStationId()

	row = m.place()
	if row < none || !m.passes(m.visible()[row]) {
		m.filter.Reset()
	}
}

func (m *Model) toggleMark() tea.Cmd {
	if m.marked[m.selected] {
		delete(m.marked, m.selected)
	} else if m.selected != "" {
		m.marked[m.selected] = true
	}

	// The table can be hidden, and then it does not know a new station yet.
	stations := m.visible()
	if row := m.place() + 1; row < len(stations) {
		m.selected = stations[row].GetStationId()
	}

	return nil
}

// toggleAll marks every station that passes the filter, or none when all of
// them are marked.
func (m *Model) toggleAll() tea.Cmd {
	stations := slices.DeleteFunc(m.visible(),
		func(one *vevseapi.FleetStation) bool { return !m.passes(one) })
	hasAll := !slices.ContainsFunc(stations,
		func(one *vevseapi.FleetStation) bool {
			return !m.marked[one.GetStationId()]
		})

	clear(m.marked)

	if hasAll {
		return nil
	}

	for _, one := range stations {
		m.marked[one.GetStationId()] = true
	}

	return nil
}

// fillStations brings the table of the stations up to date.
func (m *Model) fillStations(width, height int) {
	columns := []table.Column{
		{Title: "", Width: markWidth},
		{Title: "State", Width: stateWidth},
		{Title: stationTitle, Width: none},
	}
	if m.isZoomed {
		columns = []table.Column{
			{Title: "", Width: markWidth},
			{Title: "State", Width: stateWidth},
			{Title: stationTitle, Width: idWidth},
			{Title: "OCPP", Width: versionWidth},
			{Title: "Session", Width: numberWidth},
			{Title: "Done", Width: numberWidth},
			{Title: "Failed", Width: numberWidth},
			{Title: "Ended", Width: numberWidth},
			{Title: "Step", Width: none},
		}
	}

	stations := m.visible()
	rows := make([]table.Row, len(stations))

	for index, one := range stations {
		rows[index] = m.stationRow(one)
	}

	setGrid(&m.stations, width, height, columns, rows)
	m.stations.SetCursor(m.place())
}

func (m *Model) stationRow(one *vevseapi.FleetStation) table.Row {
	mark, name := space, m.colors.plain
	if one.GetStationId() == m.selected {
		name = m.colors.strong
	}

	if m.marked[one.GetStationId()] {
		mark = m.colors.key.Render("✓")
	}

	if m.isSingle(one.GetStationId()) {
		return table.Row{
			space + space + mark, m.stateText(one),
			name.Render(clean(one.GetStationId())),
			clean(one.GetOcppVersion()), "", "", "", "", m.stepText(one),
		}
	}

	return table.Row{
		space + space + mark, m.stateText(one),
		name.Render(clean(one.GetStationId())),
		clean(one.GetOcppVersion()), count(one.GetSession()),
		count(one.GetCompleted()), count(one.GetFailed()),
		count(one.GetEnded()), m.stepText(one),
	}
}

// stateText returns the state with its symbol.
func (m *Model) stateText(one *vevseapi.FleetStation) string {
	symbol, ink := m.colors.state(fleet.State(one.GetState()))
	if one.GetState() == string(fleet.Starting) {
		symbol = m.spinner.View()
	}

	return paint(ink, symbol+space+clean(one.GetState()))
}

// stepText returns the step of the script, or the error of the station. A
// script that the user runs comes first.
func (m *Model) stepText(one *vevseapi.FleetStation) string {
	if run, isRunning := m.runs[one.GetStationId()]; isRunning {
		return m.colors.plain.Render(clean(run.text()))
	}

	if one.GetError() != "" {
		return paint(m.colors.bad, clean(one.GetError()))
	}

	return m.colors.faint.Render(clean(one.GetStep()))
}

// stationsPanel lists the stations.
func (m *Model) stationsPanel() panel {
	note := fmt.Sprintf("%d/%d", m.place()+1, len(m.visible()))
	if len(m.marked) > none {
		note = strconv.Itoa(len(m.marked)) + " ✓  " + note
	}

	title := "[2] Stations"
	if m.filter.Value() != "" {
		title += " /" + clean(m.filter.Value())
	}

	return panel{
		title: title, note: note, border: m.colors.line,
		lines: gridLines(&m.stations),
	}
}

// fillEvents brings the table of the events up to date. The cursor stays on
// the newest event until the user moves it up. Then it stays on its event,
// also when the server drops the oldest ones.
func (m *Model) fillEvents(width, height int) {
	entries := m.fleet.GetLog()
	rows := make([]table.Row, len(entries))

	for index, one := range entries {
		rows[index] = table.Row{
			space, m.colors.faint.Render(clock(one.GetTime())),
			m.colors.plain.Render(clean(one.GetStationId())),
			m.colors.plain.Render(clean(
				strings.TrimPrefix(one.GetText(), "event: "))),
		}
	}

	cursor := m.events.Cursor()
	isLast := cursor >= len(m.events.Rows())-1
	dropped := m.droppedBefore(cursor, entries)
	m.shown = entries

	setGrid(&m.events, width, height, []table.Column{
		{Title: "", Width: 1},
		{Title: "Time", Width: clockWidth},
		{Title: stationTitle, Width: shortWidth},
		{Title: "Event", Width: none},
	}, rows)

	if isLast {
		m.events.SetCursor(len(rows) - 1)
	} else {
		m.events.SetCursor(cursor - dropped)
	}
}

// droppedBefore returns how many places the entry in row moved up since the
// table was filled last, or 0 when it is not there any more.
func (m *Model) droppedBefore(row int, entries []*vevseapi.FleetEntry) int {
	if row < none || row >= len(m.shown) {
		return none
	}

	for place := min(row, len(entries)-1); place >= none; place-- {
		if proto.Equal(entries[place], m.shown[row]) {
			return row - place
		}
	}

	return none
}

// eventsPanel lists the events of the fleet.
func (m *Model) eventsPanel() panel {
	return panel{
		title: "[3] Events", note: strconv.Itoa(len(m.fleet.GetLog())),
		border: m.colors.line,
		lines:  gridLines(&m.events),
	}
}

// progress returns a bar with the part of the sessions that ended. A fleet
// that runs until it is stopped has none.
func (m *Model) progress(ended int32, width int) string {
	planned := int(m.fleet.GetSessions()) * len(m.fleet.GetStations())
	if planned == none {
		return ""
	}

	bar := progress.New(progress.WithWidth(width-frameWidth),
		progress.WithColors(m.colors.accent))
	bar.EmptyColor = m.colors.line
	bar.PercentageStyle = m.colors.plain

	return bar.ViewAs(float64(ended) / float64(planned))
}

// machineLine shows the load of the machine, in red while it is too busy
// for more stations.
func (m *Model) machineLine(labelWidth int) string {
	now := m.fleet.GetMachine()
	if now == nil {
		return ""
	}

	text := m.colors.plain.Render(loadText(now))
	if now.GetBusy() {
		text = paint(m.colors.bad, loadText(now))
	}

	return m.colors.faint.Render(fit("Machine", labelWidth)) + text
}

// noFleetPanel stands in for the counts while only single stations run.
func (m *Model) noFleetPanel() panel {
	return panel{
		title: "[1] Fleet", note: "", border: m.colors.line,
		lines: append([]string{
			m.colors.plain.Render("No fleet runs. ") +
				m.colors.key.Render(m.keys.fleet.Help().Key) +
				m.colors.plain.Render(" starts one."),
		}, m.safeLines()...),
	}
}

// fleetPanel counts the charging sessions.
func (m *Model) fleetPanel(width int) panel {
	if m.fleet == nil {
		return m.noFleetPanel()
	}

	var completed, failed, ended int32

	for _, one := range m.fleet.GetStations() {
		completed += one.GetCompleted()
		failed += one.GetFailed()
		ended += one.GetEnded()
	}

	const (
		labelWidth = 18
		loadWidth  = 10
	)

	line := func(label string, count int32) string {
		return m.colors.faint.Render(fit(label, labelWidth)) +
			m.colors.strong.Render(strconv.Itoa(int(count)))
	}

	each := "sessions without end"
	if m.fleet.GetSessions() > none {
		each = strconv.Itoa(int(m.fleet.GetSessions())) + " sessions each"
	}

	return panel{
		title: "[1] Fleet", note: each, border: m.colors.line,
		lines: []string{
			line("Completed", completed),
			line("Failed", failed),
			line("Ended by an event", ended),
			m.machineLine(loadWidth),
			m.progress(completed+failed+ended, width),
		},
	}
}
