// SPDX-License-Identifier: MIT

package tui

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// choice is a key with what it does.
type choice struct {
	key.Binding

	run func() tea.Cmd
}

// menu is a window with choices. The user takes one with its key, with
// enter or with the mouse.
type menu struct {
	title   string
	choices []choice
	grid    table.Model
	// isText is true for a window that only shows lines.
	isText bool
	// lines has the number of the line that each row shows a part of.
	lines []int
	width int
	// open makes the same window for the present size of the terminal.
	open func()
}

// openMenu opens a window with choices.
func (m *Model) openMenu(title string, choices []choice) {
	const keyWidth = 6

	rows := make([]table.Row, len(choices))
	numbers := make([]int, len(choices))

	for index, one := range choices {
		numbers[index] = index
		rows[index] = table.Row{
			space, m.colors.key.Render(one.Help().Key),
			m.colors.plain.Render(one.Help().Desc),
		}
	}

	// A small terminal shows a part of the menu.
	height := min(len(choices), m.height-barsHeight-frameHeight) + 1
	grid := newGrid(&m.colors, &m.keys)
	setGrid(&grid, windowWidth-frameWidth, height, []table.Column{
		{Title: "", Width: 1},
		{Title: "", Width: keyWidth},
		{Title: "", Width: none},
	}, rows)

	m.menu = &menu{
		title: title, choices: choices, grid: grid, isText: false,
		lines: numbers, width: windowWidth,
		open: func() { m.openMenu(title, choices) },
	}
}

// resizeMenu opens the window again in the new size of the terminal, at the
// same line.
func (m *Model) resizeMenu() {
	if m.menu == nil || len(m.menu.lines) == none || m.isTooSmall() {
		return
	}

	line := m.menu.lines[m.menu.grid.Cursor()]
	m.menu.open()
	m.menu.grid.SetCursor(slices.Index(m.menu.lines, line))
}

// openText opens a window with lines, as wide as they need. A line that is
// wider than the screen goes on in the next row.
func (m *Model) openText(title string, lines []string) {
	const cursorWidth = 3 // its column, and the space of each cell

	const around = cursorWidth + frameWidth

	width := windowWidth
	rows := make([]table.Row, none, len(lines))
	numbers := make([]int, none, len(lines))

	for number, line := range lines {
		whole := lipgloss.Wrap(clean(line), m.width-around, "")
		width = max(width, lipgloss.Width(whole)+around)

		for _, part := range linesOf(whole) {
			rows = append(rows, table.Row{space, m.colors.plain.Render(part)})
			numbers = append(numbers, number)
		}
	}

	width = min(width, m.width)
	height := min(len(rows), m.height-barsHeight-frameHeight) + 1
	grid := newGrid(&m.colors, &m.keys)
	setGrid(&grid, width-frameWidth, height, []table.Column{
		{Title: "", Width: 1}, {Title: "", Width: none},
	}, rows)

	m.menu = &menu{
		title: title, choices: nil, grid: grid, isText: true,
		lines: numbers, width: width,
		open: func() { m.openText(title, lines) },
	}
}

// linesOf splits a text into its lines.
func linesOf(text string) []string { return strings.Split(text, "\n") }

// openKeys opens the menu with every key that works now.
func (m *Model) openKeys() {
	m.openMenu("Keys of vevse "+m.cfg.Version, m.commands())
}

// ask opens a question. Its first answer is yes.
func (m *Model) ask(text string, yes func() tea.Cmd) {
	m.openMenu(text, []choice{
		{m.keys.yes, yes},
		{m.keys.no, func() tea.Cmd { return nil }},
	})
}

// pressMenu takes a key of the open menu.
func (m *Model) pressMenu(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.back), key.Matches(msg, m.keys.menu):
		m.menu = nil

		return nil
	case key.Matches(msg, m.keys.open):
		return m.choose(m.menu.grid.Cursor())
	}

	for index, one := range m.menu.choices {
		if key.Matches(msg, one.Binding) {
			return m.choose(index)
		}
	}

	m.menu.grid, _ = m.menu.grid.Update(msg) // it has no commands

	return nil
}

// clickMenu takes a click on a line of the menu.
func (m *Model) clickMenu(line int) tea.Cmd {
	if !clickGrid(&m.menu.grid, &m.colors, line+1) || m.menu.isText {
		return nil
	}

	return m.choose(m.menu.grid.Cursor())
}

// choose closes the menu and does a choice.
func (m *Model) choose(index int) tea.Cmd {
	if m.menu.isText {
		m.menu = nil

		return nil
	}

	run := m.menu.choices[index].run
	m.menu = nil

	return run()
}

// panel draws the menu. The table has no names of columns to show.
func (n *menu) panel(colors *theme) panel {
	note := "enter takes, esc closes"
	if n.isText {
		note = "esc closes"
	}

	return panel{
		title: n.title, note: note,
		border: colors.accent, lines: highlight(gridLines(&n.grid), colors)[1:],
	}
}
