// SPDX-License-Identifier: MIT

package tui

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"

	"charm.land/bubbles/v2/table"
	"github.com/evcorehq/virtual-evse/vevseapi"
)

// The widths of the columns of the answers, in cells.
const (
	countWidth   = 6
	averageWidth = 9
	// versionWidth fits "2.0.1".
	versionWidth = 5
	// actionWidth fits the longest action, SecurityEventNotification.
	actionWidth = 25
	// timesWidth is the room for the numbers of the answers.
	timesWidth = 36
	// shortAction is the least room to add the version.
	shortAction = 18
	// The places of the columns that depend on the width.
	actionColumn  = 1
	versionColumn = 2
)

// fillAnswers brings the table of the answers up to date: how the CSMS
// answers each action, with the slowest one first.
func (m *Model) fillAnswers(width, height int) {
	answers := slices.SortedStableFunc(slices.Values(m.fleet.GetAnswers()),
		func(one, other *vevseapi.FleetAnswers) int {
			return cmp.Compare(other.GetLongest().AsDuration(),
				one.GetLongest().AsDuration())
		})
	rows := make([]table.Row, len(answers))

	for index, one := range answers {
		refused := m.colors.plain
		if one.GetRefused() > none {
			refused = refused.Foreground(m.colors.bad)
		}

		rows[index] = table.Row{
			space, m.colors.plain.Render(clean(one.GetAction())),
			clean(one.GetOcppVersion()),
			strconv.FormatInt(one.GetCount(), decimal),
			refused.Render(strconv.FormatInt(one.GetRefused(), decimal)),
			millis(one.GetAverage().AsDuration()),
			millis(one.GetLongest().AsDuration()),
		}
	}

	columns := []table.Column{
		{Title: "", Width: 1},
		{Title: "Request", Width: min(actionWidth, width-timesWidth)},
		{Title: "OCPP", Width: versionWidth},
		{Title: "Count", Width: countWidth},
		{Title: "Refused", Width: numberWidth},
		{Title: "Average", Width: averageWidth},
		{Title: "Longest", Width: none},
	}

	// A narrow panel has no room for the version.
	if width < timesWidth+shortAction {
		columns = slices.Delete(columns, versionColumn, versionColumn+1)
		for index, row := range rows {
			rows[index] = slices.Delete(row, versionColumn, versionColumn+1)
		}
	} else {
		columns[actionColumn].Width = min(actionWidth,
			width-timesWidth-versionWidth-1)
	}

	setGrid(&m.answers, width, height, columns, rows)
}

// answersPanel shows how the CSMS answers.
func (m *Model) answersPanel() panel {
	return panel{
		title: "[0] Answers of the CSMS", note: "slowest first",
		border: m.colors.line,
		lines:  gridLines(&m.answers),
	}
}

// messagesPanel shows the OCPP messages of the selected station.
func (m *Model) messagesPanel() panel {
	if m.traffic == nil {
		return panel{
			title: trafficTitle[m.showsSession], note: "",
			border: m.colors.line, lines: nil,
		}
	}

	return m.traffic.panel(&m.colors)
}

// detailPanel tells what the selected station does.
func (m *Model) detailPanel() panel {
	const labelWidth = 9

	stations := m.visible()
	place := m.place()

	if place < none {
		return panel{
			title: stationTitle, note: "", border: m.colors.line,
			lines: []string{m.colors.faint.Render("No station is selected.")},
		}
	}

	one := stations[place]
	line := func(label, value string) string {
		return m.colors.faint.Render(fit(label, labelWidth)) + value
	}

	if m.isSingle(one.GetStationId()) {
		return m.singlePanel(one, line)
	}

	session := count(one.GetSession())
	if m.fleet.GetSessions() > none {
		session += " of " + count(m.fleet.GetSessions())
	}

	if one.GetCar() != "" {
		session += ", " + clean(one.GetCar())
	}

	return panel{
		title: clean(one.GetStationId()),
		note: "OCPP " + clean(one.GetOcppVersion()) + ", card " +
			clean(one.GetCard()),
		border: m.colors.line,
		lines: []string{
			line("State", m.stateText(one)),
			line("Session", m.colors.plain.Render(fmt.Sprintf(
				"%s (%d done, %d failed, %d ended)", session,
				one.GetCompleted(), one.GetFailed(), one.GetEnded()))),
			line("Step", m.stepText(one)),
		},
	}
}
