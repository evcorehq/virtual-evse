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
	// center puts the cursor in the middle of a long list.
	center = 2
)

// The widths of the columns, in cells.
const (
	markWidth    = 4
	idWidth      = 14
	stateWidth   = 12
	numberWidth  = 8
	requestWidth = 19
	countWidth   = 6
)

// stationColumns are the columns of the Stations panel: marks, identity,
// state, session, completed, failed and ended. The step or the error has
// the rest.
func stationColumns() []int {
	return []int{
		markWidth, idWidth, stateWidth,
		numberWidth, numberWidth, numberWidth, numberWidth,
	}
}

// answerColumns are the columns of the answers: action, count, refused and
// average. The longest time has the rest.
func answerColumns() []int {
	return []int{requestWidth, countWidth, numberWidth, numberWidth}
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
		m.moveBy(m.steps(msg))
	}

	return nil
}

// steps returns how far a key moves, down when above 0.
func (m *Model) steps(msg tea.KeyPressMsg) int {
	const (
		page = 10
		far  = maxMessages
	)

	switch {
	case key.Matches(msg, m.keys.up):
		return -1
	case key.Matches(msg, m.keys.down):
		return 1
	case key.Matches(msg, m.keys.pageUp):
		return -page
	case key.Matches(msg, m.keys.pageDown):
		return page
	case key.Matches(msg, m.keys.first):
		return -far
	case key.Matches(msg, m.keys.last):
		return far
	default:
		return none
	}
}

// moveBy moves the cursor, and stops at both ends of the list.
func (m *Model) moveBy(steps int) {
	stations := m.fleet.GetStations()
	last := len(stations) - 1

	if last >= none {
		m.selected = stations[min(max(none, m.place()+steps),
			last)].GetStationId()
	}
}

func (m *Model) toggleMark() {
	if m.marked[m.selected] {
		delete(m.marked, m.selected)
	} else {
		m.marked[m.selected] = true
	}

	m.moveBy(1)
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

// drawFleet draws the sessions, the answers, the stations and the events.
func (m *Model) drawFleet(height int) string {
	rest := height - overviewHeight
	eventsHeight := max(eventsMinHeight, rest/eventsShare)

	return strings.Join([]string{
		lipgloss.JoinHorizontal(lipgloss.Top,
			m.sessionsPanel().
				render(&m.colors, sessionsWidth, overviewHeight),
			m.answersPanel().
				render(&m.colors, m.width-sessionsWidth, overviewHeight)),
		m.stationsPanel(rest-eventsHeight).
			render(&m.colors, m.width, rest-eventsHeight),
		m.eventsPanel("", eventsHeight).
			render(&m.colors, m.width, eventsHeight),
	}, "\n")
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
		},
	}
}

// answersPanel says how the CSMS answers. When there is no room for every
// action, it shows the slowest ones.
func (m *Model) answersPanel() panel {
	answers := slowest(m.fleet.GetAnswers(),
		overviewHeight-frameHeight-columnsLine)
	widths := answerColumns()
	lines := make([]string, none, columnsLine+len(answers))
	lines = append(lines, m.colors.faint.Render(columns(widths,
		"Request", "Count", "Refused", "Average", "Longest")))

	for _, one := range answers {
		refused := m.colors.plain
		if one.GetRefused() > none {
			refused = refused.Foreground(m.colors.bad)
		}

		lines = append(lines, columns(widths,
			m.colors.plain.Render(clean(one.GetAction())),
			strconv.FormatInt(one.GetCount(), decimal),
			refused.Render(strconv.FormatInt(one.GetRefused(), decimal)),
			millis(one.GetAverage().AsDuration()),
			millis(one.GetLongest().AsDuration())))
	}

	return panel{
		title: "Answers of the CSMS", note: "", border: m.colors.line,
		lines: lines,
	}
}

// stationsPanel lists the stations around the cursor.
func (m *Model) stationsPanel(height int) panel {
	stations := m.fleet.GetStations()
	room := height - frameHeight - columnsLine
	first := max(none, min(m.place()-room/center, len(stations)-room))
	last := min(len(stations), first+room)
	lines := make([]string, none, height)
	lines = append(lines, m.colors.faint.Render(columns(stationColumns(),
		"", "Station", "State", "Session", "Done", "Failed", "Ended",
		"Step")))

	for _, one := range stations[first:last] {
		lines = append(lines, m.stationLine(one))
	}

	note := fmt.Sprintf("%d to %d of %d", first+1, last, len(stations))
	if len(m.marked) > none {
		note = strconv.Itoa(len(m.marked)) + " marked, " + note
	}

	return panel{
		title: "Stations", note: note, border: m.colors.accent, lines: lines,
	}
}

func (m *Model) stationLine(one *vevseapi.FleetStation) string {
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

	return columns(stationColumns(), cursor+space+mark,
		name.Render(clean(one.GetStationId())), m.stateText(one),
		count(one.GetSession()), count(one.GetCompleted()),
		count(one.GetFailed()), count(one.GetEnded()), step)
}

// stateText returns the state with its symbol.
func (m *Model) stateText(one *vevseapi.FleetStation) string {
	symbol, ink := m.colors.state(fleet.State(one.GetState()))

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
				fit(clean(one.GetStationId()), idWidth))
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
