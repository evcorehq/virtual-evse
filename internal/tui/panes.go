// SPDX-License-Identifier: MIT

package tui

import (
	"strconv"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// pane is a panel of the screen. Its number is the key that goes to it.
type pane int

// The side panes choose what the main pane shows.
const (
	mainPane pane = iota
	fleetPane
	stationsPane
	eventsPane
	// detailPane stands above the messages. It never has the focus.
	detailPane
	// actionsPane stands in the place of the side panes.
	actionsPane
)

// The sizes of the panes, in cells.
const (
	sideMinWidth = 36
	sideMaxWidth = 48
	sidePercent  = 35
	allPercent   = 100
	fleetHeight  = 7
	// The Events pane takes a fourth of the height, at least this much.
	eventsMinHeight = 6
	eventsShare     = 4
	detailHeight    = 5
)

// box is the place of a pane on the screen.
type box struct {
	pane                pane
	x, y, width, height int
}

// boxes returns the panes on the screen. A zoomed one stands alone.
func (m *Model) boxes() []box {
	height := m.height - barsHeight

	if m.isZoomed {
		return []box{{m.focus, none, 1, m.width, height}}
	}

	side := min(max(sideMinWidth, m.width*sidePercent/allPercent),
		sideMaxWidth)
	events := max(eventsMinHeight, height/eventsShare)
	stations := height - fleetHeight - events
	boxes := []box{
		{fleetPane, none, 1, side, fleetHeight},
		{stationsPane, none, 1 + fleetHeight, side, stations},
		{eventsPane, none, 1 + fleetHeight + stations, side, events},
	}
	right := m.width - side

	if m.side == actionsPane {
		boxes = []box{{actionsPane, none, 1, side, height}}
	}

	if m.side == fleetPane {
		return append(boxes, box{mainPane, side, 1, right, height})
	}

	return append(boxes, box{detailPane, side, 1, right, detailHeight},
		box{
			mainPane, side, 1 + detailHeight, right, height - detailHeight,
		})
}

// goTo gives a pane the focus.
func (m *Model) goTo(target pane) {
	m.focus = target
	if target != mainPane {
		m.side = target
	}
}

// goBy goes to the side pane that is steps further. The main pane goes back
// to the side pane that it belongs to.
func (m *Model) goBy(steps int) {
	const sides = 3

	if m.focus == mainPane {
		m.goTo(m.side)

		return
	}

	if m.focus == actionsPane {
		m.focus = mainPane // it stays on the screen

		return
	}

	place := int(m.focus-fleetPane) + steps + sides
	m.goTo(fleetPane + pane(place%sides))
}

// goBack leaves what was opened last.
func (m *Model) goBack() {
	switch {
	case m.focus == mainPane:
		m.goTo(m.side)
	case m.isZoomed:
		m.isZoomed = false
	case m.focus == actionsPane:
		m.goTo(stationsPane)
	case m.filter.Value() != "":
		m.filter.Reset()
	default:
		clear(m.marked)
	}
}

// pressPane takes a key that goes to a pane. It returns false for any other
// key.
func (m *Model) pressPane(msg tea.KeyPressMsg) bool {
	switch {
	case key.Matches(msg, m.keys.left):
		m.goBy(-1)
	case key.Matches(msg, m.keys.right):
		m.goBy(1)
	case key.Matches(msg, m.keys.numbers):
		number, _ := strconv.Atoi(msg.String()) // the keys are numbers
		m.goTo(pane(number))
	case key.Matches(msg, m.keys.open):
		m.goTo(mainPane)
	case key.Matches(msg, m.keys.back):
		m.goBack()
	default:
		return false
	}

	return true
}

// pressMove passes a key on to the pane that has the focus.
func (m *Model) pressMove(msg tea.KeyPressMsg) {
	// The tables have no commands.
	switch {
	case m.focus == stationsPane:
		m.stations, _ = m.stations.Update(msg)
		m.selectStation()
	case m.focus == eventsPane:
		m.events, _ = m.events.Update(msg)
		m.selectEvent()
	case m.focus == actionsPane:
		m.moveActions(msg)
	case m.side == fleetPane:
		m.answers, _ = m.answers.Update(msg)
	case m.traffic != nil:
		m.traffic.scroll(msg, &m.keys)
	default:
	}
}

// wheel scrolls the pane under the pointer, down when lines is above 0.
func (m *Model) wheel(target pane, lines int) {
	switch {
	case target == stationsPane:
		m.stations.SetCursor(m.stations.Cursor() + lines)
		m.selectStation()
	case target == eventsPane:
		m.events.SetCursor(m.events.Cursor() + lines)
		m.selectEvent()
	case target == actionsPane:
		m.actions.SetCursor(m.actions.Cursor() + lines)
	case target == mainPane && m.side == fleetPane:
		m.answers.SetCursor(m.answers.Cursor() + lines)
	case target == mainPane && m.traffic != nil:
		m.traffic.wheel(lines)
	default:
	}
}

// The names of the layers that are not panes.
const (
	windowLayer = "window"
	footerLayer = "footer"
)

// name returns the name of the layer of a pane.
func (p pane) name() string { return strconv.Itoa(int(p)) }

// point takes the wheel and the buttons of the mouse.
func (m *Model) point(msg tea.MouseMsg) tea.Cmd {
	const lines = 3

	if m.isTooSmall() || m.form != nil || m.isEmpty() && m.menu == nil {
		return nil
	}

	mouse := msg.Mouse()
	hit := m.layers().Hit(mouse.X, mouse.Y)

	switch mouse.Button { //nolint:exhaustive // the others do nothing
	case tea.MouseWheelUp:
		m.roll(hit, -lines)
	case tea.MouseWheelDown:
		m.roll(hit, lines)
	case tea.MouseLeft:
		return m.click(hit, mouse.Y)
	default:
	}

	return nil
}

// roll turns the wheel over a layer.
func (m *Model) roll(hit lipgloss.LayerHit, lines int) {
	number, err := strconv.Atoi(hit.ID())

	switch {
	case m.menu != nil:
		m.menu.grid.SetCursor(m.menu.grid.Cursor() + lines)
	case err == nil:
		m.wheel(pane(number), lines)
	default:
	}
}

// click takes a click on a layer, at line y of the screen.
func (m *Model) click(hit lipgloss.LayerHit, y int) tea.Cmd {
	line := y - hit.Bounds().Min.Y - 1 // the border

	switch {
	case m.menu != nil && hit.ID() == windowLayer:
		return m.clickMenu(line)
	case m.menu != nil:
		m.menu = nil

		return nil
	case hit.ID() == footerLayer:
		m.openKeys()

		return nil
	default:
		number, err := strconv.Atoi(hit.ID())
		if err == nil && pane(number) == actionsPane {
			m.goTo(actionsPane)

			return m.clickAction(line)
		}

		if err == nil {
			m.clickPane(pane(number), line)
		}

		return nil
	}
}

// clickPane goes to a pane and to the row under the pointer. A click on the
// row that has the cursor opens it.
func (m *Model) clickPane(target pane, line int) {
	hadFocus := m.focus == target

	if target == detailPane {
		target = mainPane
	}

	m.goTo(target)

	var clicked bool

	switch target { //nolint:exhaustive // the others have no rows
	case stationsPane:
		before := m.selected
		clicked = clickGrid(&m.stations, &m.colors, line)
		m.selectStation()
		clicked = clicked && before == m.selected
	case eventsPane:
		before := m.events.Cursor()
		clicked = clickGrid(&m.events, &m.colors, line)
		m.selectEvent()
		clicked = clicked && before == m.events.Cursor()
	default:
	}

	if hadFocus && clicked {
		m.goTo(mainPane)
	}
}
