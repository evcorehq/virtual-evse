// SPDX-License-Identifier: MIT

package tui

import (
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// The sizes of the station screen, in cells.
const (
	stationHeight = 8
	stationWidth  = 40
)

// pressStation takes a key of the station screen.
func (m *Model) pressStation(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.back):
		m.unfollow()
	case key.Matches(msg, m.keys.left):
		return m.turn(-1)
	case key.Matches(msg, m.keys.right):
		return m.turn(1)
	default:
		m.traffic.scroll(msg, &m.keys)
	}

	return nil
}

// turn opens another station.
func (m *Model) turn(steps int) tea.Cmd {
	before := m.selected
	m.stations.SetCursor(m.place() + steps)
	m.selectRow()

	if m.selected == before {
		return nil
	}

	return m.follow(m.selected)
}

// drawStation draws a station, its events and its OCPP messages.
func (m *Model) drawStation(height int) string {
	return lipgloss.JoinHorizontal(lipgloss.Top,
		m.stationPanel().render(&m.colors, stationWidth, stationHeight),
		m.eventsPanel(m.selected, stationHeight).
			render(&m.colors, m.width-stationWidth, stationHeight),
	) + "\n" + m.traffic.panel(&m.colors).
		render(&m.colors, m.width, height-stationHeight)
}

// stationPanel tells what the station does.
func (m *Model) stationPanel() panel {
	const labelWidth = 10

	one := m.fleet.GetStations()[max(none, m.place())]
	line := func(label, value string) string {
		return m.colors.faint.Render(fit(label, labelWidth)) + value
	}

	session := count(one.GetSession())
	if m.fleet.GetSessions() > none {
		session += " of " + count(m.fleet.GetSessions())
	}

	lines := []string{
		line("State", m.stateText(one)),
		line("Step", m.colors.plain.Render(clean(one.GetStep()))),
		line("Card", m.colors.plain.Render(clean(one.GetCard()))),
		line("Session", m.colors.plain.Render(session)),
		line("Sessions", m.colors.plain.Render(fmt.Sprintf(
			"%d done, %d failed, %d ended",
			one.GetCompleted(), one.GetFailed(), one.GetEnded()))),
	}

	if one.GetError() != "" {
		lines = append(lines, paint(m.colors.bad, clean(one.GetError())))
	}

	return panel{
		title: clean(one.GetStationId()), note: "",
		border: m.colors.accent, lines: lines,
	}
}
