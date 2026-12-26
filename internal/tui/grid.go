// SPDX-License-Identifier: MIT

package tui

import (
	"strings"

	"charm.land/bubbles/v2/table"
	"charm.land/lipgloss/v2"
)

// newGrid returns a table without rows. Its columns have one cell between
// them, and the marks of a row show the cursor.
func newGrid(colors *theme, keys *keyMap) table.Model {
	cell := lipgloss.NewStyle().PaddingRight(1)

	return table.New(
		table.WithFocused(true),
		table.WithKeyMap(keys.table()),
		table.WithStyles(table.Styles{
			Header: cell.Inherit(colors.faint), Cell: cell,
			Selected: lipgloss.NewStyle(),
		}),
	)
}

// setGrid gives a table its size and its content. The last column takes the
// room that the others leave.
func setGrid(
	grid *table.Model,
	width, height int,
	columns []table.Column,
	rows []table.Row,
) {
	last := &columns[len(columns)-1]
	last.Width = width - 1

	for _, one := range columns[:len(columns)-1] {
		last.Width -= one.Width + 1
	}

	grid.SetColumns(columns)
	grid.SetWidth(width)
	grid.SetHeight(height)
	grid.SetRows(rows)
}

// gridLines returns the lines of a table.
func gridLines(grid *table.Model) []string {
	return strings.Split(grid.View(), "\n")
}
