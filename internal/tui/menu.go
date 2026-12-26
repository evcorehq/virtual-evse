// SPDX-License-Identifier: MIT

package tui

import (
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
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
}

// openMenu opens a window with choices.
func (m *Model) openMenu(title string, choices []choice) {
	const keyWidth = 6

	rows := make([]table.Row, len(choices))
	for index, one := range choices {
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

	m.menu = &menu{title: title, choices: choices, grid: grid}
}

// openKeys opens the menu with every key that works now.
func (m *Model) openKeys() { m.openMenu("Keys", m.commands()) }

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
	if !clickGrid(&m.menu.grid, &m.colors, line+1) {
		return nil
	}

	return m.choose(m.menu.grid.Cursor())
}

// choose closes the menu and does a choice.
func (m *Model) choose(index int) tea.Cmd {
	run := m.menu.choices[index].run
	m.menu = nil

	return run()
}

// panel draws the menu. The table has no names of columns to show.
func (n *menu) panel(colors *theme) panel {
	return panel{
		title: n.title, note: "enter takes, esc closes",
		border: colors.accent, lines: highlight(gridLines(&n.grid), colors)[1:],
	}
}
