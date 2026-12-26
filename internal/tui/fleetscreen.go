// SPDX-License-Identifier: MIT

package tui

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/progress"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/evcorehq/virtual-evse/fleet"
	"github.com/evcorehq/virtual-evse/vevseapi"
)

// The sizes of the fleet screen, in cells.
const (
	overviewHeight = 7
	sessionsWidth  = 28
	// The Events panel takes a third of the room, at least this much.
	eventsMinHeight = 5
	eventsShare     = 3
	// columnsLine is the line with the names of the columns.
	columnsLine = 1
)

// The widths of the columns, in cells.
const (
	markWidth    = 3
	idWidth      = 13
	stateWidth   = 11
	numberWidth  = 7
	countWidth   = 5
	averageWidth = 7
	// requestWidth fits the longest action, SecurityEventNotification.
	requestWidth = 25
	// timesWidth is the room for the numbers of the answers.
	timesWidth = 32
)

// stationColumns are the columns of the Stations panel. The step or the
// error has the rest.
func stationColumns() []table.Column {
	return []table.Column{
		{Title: "", Width: markWidth},
		{Title: "Station", Width: idWidth},
		{Title: "State", Width: stateWidth},
		{Title: "Session", Width: numberWidth},
		{Title: "Done", Width: numberWidth},
		{Title: "Failed", Width: numberWidth},
		{Title: "Ended", Width: numberWidth},
		{Title: "Step", Width: none},
	}
}

// answerColumns are the columns of the answers in a panel of width cells.
func answerColumns(width int) []table.Column {
	return []table.Column{
		{Title: "Request", Width: min(requestWidth, width-timesWidth)},
		{Title: "Count", Width: countWidth},
		{Title: "Refused", Width: numberWidth},
		{Title: "Average", Width: averageWidth},
		{Title: "Longest", Width: none},
	}
}

// pressFleet takes a key of the fleet screen.
func (m *Model) pressFleet(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.open):
		return m.follow(m.selected)
	case key.Matches(msg, m.keys.mark):
		m.toggleMark()
	case key.Matches(msg, m.keys.markAll):
		m.toggleAll()
	default:
		m.stations, _ = m.stations.Update(msg) // it has no commands
		m.selectRow()
	}

	return nil
}

// selectRow selects the station under the cursor of the table.
func (m *Model) selectRow() {
	stations := m.fleet.GetStations()
	if len(stations) > none {
		m.selected = stations[m.stations.Cursor()].GetStationId()
	}
}

func (m *Model) toggleMark() {
	if m.marked[m.selected] {
		delete(m.marked, m.selected)
	} else {
		m.marked[m.selected] = true
	}

	m.stations.MoveDown(1)
	m.selectRow()
}

// toggleAll marks every station, or none when all are marked.
func (m *Model) toggleAll() {
	stations := m.fleet.GetStations()
	hasAll := len(m.marked) == len(stations)

	clear(m.marked)

	if hasAll {
		return
	}

	for _, one := range stations {
		m.marked[one.GetStationId()] = true
	}
}

// setSpeed asks the server for a speed. The server knows the limits.
func (m *Model) setSpeed(speed int32) tea.Cmd {
	return m.call(fmt.Sprintf("speed %dx", speed),
		func(ctx context.Context) error {
			_, err := m.cfg.Fleets.SetFleetSpeed(ctx,
				&vevseapi.SetFleetSpeedRequest{Speed: speed})

			return err //nolint:wrapcheck // reason reads the gRPC status
		})
}

// eventsHeight returns the height of the Events panel on a screen of height
// cells. The Stations panel takes the rest.
func eventsHeight(height int) int {
	return max(eventsMinHeight, (height-overviewHeight)/eventsShare)
}

// drawFleet draws the sessions, the answers, the stations and the events.
func (m *Model) drawFleet(height int) string {
	events := eventsHeight(height)
	stations := height - overviewHeight - events

	return strings.Join([]string{
		lipgloss.JoinHorizontal(lipgloss.Top,
			m.sessionsPanel().
				render(&m.colors, sessionsWidth, overviewHeight),
			m.answersPanel(m.width-sessionsWidth).
				render(&m.colors, m.width-sessionsWidth, overviewHeight)),
		m.stationsPanel().render(&m.colors, m.width, stations),
		m.eventsPanel("", events).render(&m.colors, m.width, events),
	}, "\n")
}

// progress returns a bar with the part of the sessions that ended. A fleet
// that runs until it is stopped has none.
func (m *Model) progress(ended int32) string {
	planned := int(m.fleet.GetSessions()) * len(m.fleet.GetStations())
	if planned == none {
		return ""
	}

	bar := progress.New(progress.WithWidth(sessionsWidth-frameWidth),
		progress.WithColors(m.colors.accent))
	bar.EmptyColor = m.colors.line
	bar.PercentageStyle = m.colors.plain

	return bar.ViewAs(float64(ended) / float64(planned))
}

// sessionsPanel counts the charging sessions.
func (m *Model) sessionsPanel() panel {
	var completed, failed, ended int32

	for _, one := range m.fleet.GetStations() {
		completed += one.GetCompleted()
		failed += one.GetFailed()
		ended += one.GetEnded()
	}

	const labelWidth = 18

	line := func(label string, count int32) string {
		return m.colors.faint.Render(fit(label, labelWidth)) +
			m.colors.strong.Render(strconv.Itoa(int(count)))
	}

	each := "no end"
	if m.fleet.GetSessions() > none {
		each = strconv.Itoa(int(m.fleet.GetSessions())) + " each"
	}

	return panel{
		title: "Sessions", note: each, border: m.colors.line,
		lines: []string{
			line("Completed", completed),
			line("Failed", failed),
			line("Ended by an event", ended),
			"",
			m.progress(completed + failed + ended),
		},
	}
}

// answersPanel says how the CSMS answers. When there is no room for every
// action, it shows the slowest ones.
func (m *Model) answersPanel(width int) panel {
	const height = overviewHeight - frameHeight

	width -= frameWidth
	answers := slowest(m.fleet.GetAnswers(), height-columnsLine)
	rows := make([]table.Row, len(answers))

	for index, one := range answers {
		refused := m.colors.plain
		if one.GetRefused() > none {
			refused = refused.Foreground(m.colors.bad)
		}

		rows[index] = table.Row{
			m.colors.plain.Render(clean(one.GetAction())),
			strconv.FormatInt(one.GetCount(), decimal),
			refused.Render(strconv.FormatInt(one.GetRefused(), decimal)),
			millis(one.GetAverage().AsDuration()),
			millis(one.GetLongest().AsDuration()),
		}
	}

	grid := newGrid(&m.colors, &m.keys)
	setGrid(&grid, width, height, answerColumns(width), rows)

	return panel{
		title: "Answers of the CSMS", note: "", border: m.colors.line,
		lines: gridLines(&grid),
	}
}

// fillStations brings the table of the stations up to date.
func (m *Model) fillStations() {
	stations := m.fleet.GetStations()
	rows := make([]table.Row, len(stations))

	for index, one := range stations {
		rows[index] = m.stationRow(one)
	}

	height := m.height - barsHeight
	height -= overviewHeight + eventsHeight(height) + frameHeight
	setGrid(&m.stations, m.width-frameWidth, height,
		stationColumns(), rows)
	m.stations.SetCursor(m.place())
}

// stationsPanel lists the stations around the cursor.
func (m *Model) stationsPanel() panel {
	note := fmt.Sprintf("%d of %d", m.place()+1, len(m.fleet.GetStations()))
	if len(m.marked) > none {
		note = strconv.Itoa(len(m.marked)) + " marked, " + note
	}

	return panel{
		title: "Stations", note: note, border: m.colors.accent,
		lines: gridLines(&m.stations),
	}
}

func (m *Model) stationRow(one *vevseapi.FleetStation) table.Row {
	cursor, mark, name := space, space, m.colors.plain
	if one.GetStationId() == m.selected {
		cursor, name = m.colors.key.Render("▸"), m.colors.strong
	}

	if m.marked[one.GetStationId()] {
		mark = m.colors.key.Render("✓")
	}

	step := m.colors.faint.Render(clean(one.GetStep()))
	if one.GetError() != "" {
		step = paint(m.colors.bad, clean(one.GetError()))
	}

	return table.Row{
		cursor + space + mark,
		name.Render(clean(one.GetStationId())), m.stateText(one),
		count(one.GetSession()), count(one.GetCompleted()),
		count(one.GetFailed()), count(one.GetEnded()), step,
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

// eventsPanel returns the newest events, of one station or of all.
func (m *Model) eventsPanel(stationID string, height int) panel {
	var lines []string

	for _, one := range m.fleet.GetLog() {
		if stationID != "" && one.GetStationId() != stationID {
			continue
		}

		line := m.colors.faint.Render(clock(one.GetTime())) + space
		if stationID == "" {
			line += m.colors.plain.Render(
				fit(clean(one.GetStationId()), idWidth+1))
		}

		lines = append(lines, line+m.colors.plain.Render(
			clean(one.GetText())))
	}

	return panel{
		title: "Events", note: "", border: m.colors.line,
		lines: lines[max(none, len(lines)-height+frameHeight):],
	}
}

// slowest returns at most room answers, those with the longest time first.
func slowest(answers []*vevseapi.FleetAnswers, room int,
) []*vevseapi.FleetAnswers {
	sorted := slices.SortedStableFunc(slices.Values(answers),
		func(one, other *vevseapi.FleetAnswers) int {
			return cmp.Compare(other.GetLongest().AsDuration(),
				one.GetLongest().AsDuration())
		})

	return sorted[:min(room, len(sorted))]
}
