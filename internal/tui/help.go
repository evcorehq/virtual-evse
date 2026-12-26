// SPDX-License-Identifier: MIT

package tui

import (
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
)

// newHelp returns the drawer of the keys.
func newHelp(colors *theme) help.Model {
	made := help.New()
	made.ShortSeparator = "   "
	made.FullSeparator = "     "
	made.Styles = help.Styles{
		Ellipsis: colors.faint,
		ShortKey: colors.key, ShortDesc: colors.faint,
		ShortSeparator: colors.faint,
		FullKey:        colors.key, FullDesc: colors.plain,
		FullSeparator: colors.faint,
	}

	return made
}

// helpPanel draws the window with the keys.
func (m *Model) helpPanel() panel {
	acts := make([]key.Binding, none, len(m.keys.acts)+1)
	for _, one := range m.keys.acts {
		acts = append(acts, one.Binding)
	}

	keys := m.help.FullHelpView([][]key.Binding{
		append(acts, m.keys.command),
		{
			m.keys.start, m.keys.stop, m.keys.faster, m.keys.slower,
			m.keys.mark, m.keys.markAll, m.keys.open, m.keys.quit,
		},
	})
	lines := []string{
		m.colors.strong.Render("On the marked stations, or the one with " +
			"the cursor       Fleet"),
	}
	lines = append(lines, strings.Split(keys, "\n")...)

	return panel{
		title: "Keys", note: "any key closes", border: m.colors.accent,
		lines: append(lines, "",
			m.colors.faint.Render("After : write any action of a script, "+
				"such as demand 10 1."),
			m.colors.faint.Render("The fleet goes on after you quit.")),
	}
}

// shortHelp returns the most used keys of the screen.
func (m *Model) shortHelp() []key.Binding {
	switch {
	case m.fleet == nil:
		return []key.Binding{m.keys.start, m.keys.help, m.keys.quit}
	case m.traffic != nil:
		return []key.Binding{
			m.keys.back, m.keys.turn, m.keys.scroll, m.keys.help,
			m.keys.quit,
		}
	default:
		return []key.Binding{
			m.keys.move, m.keys.open, m.keys.mark, m.keys.help, m.keys.quit,
		}
	}
}
