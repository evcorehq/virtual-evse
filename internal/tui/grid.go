// SPDX-License-Identifier: MIT

package tui

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/table"
	"charm.land/lipgloss/v2"
)

// cursorMark stands before the row that has the cursor.
const cursorMark = "▸"

// newGrid returns a table without rows. Its columns have one cell between
// them.
func newGrid(colors *theme, keys *keyMap) table.Model {
	cell := lipgloss.NewStyle().PaddingRight(1)

	return table.New(
		table.WithFocused(true),
		table.WithKeyMap(keys.table()),
		table.WithStyles(table.Styles{
			Header: cell.Inherit(colors.faint), Cell: cell,
			Selected: lipgloss.NewStyle().Transform(func(row string) string {
				return colors.key.Render(cursorMark) +
					strings.TrimPrefix(row, space)
			}),
		}),
	)
}

// setGrid gives a table its size and its content. The last column takes the
// room that the others leave. The first cell of a row starts with a space,
// where the cursor goes.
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
	grid.SetCursor(grid.Cursor()) // keeps it in view
}

// gridLines returns the lines of a table.
func gridLines(grid *table.Model) []string {
	return strings.Split(grid.View(), "\n")
}

// highlight lets the row with the cursor stand out.
func highlight(lines []string, colors *theme) []string {
	place := cursorLine(lines, colors)
	if place >= none {
		lines[place] = bar(lines[place], colors.chosen)
	}

	return lines
}

// rowOf returns the row that has the cursor, for a list of count rows, or
// -1 when the list is empty.
func rowOf(grid *table.Model, count int) int {
	return min(max(none, grid.Cursor()), count-1)
}

// cursorLine returns the line that has the cursor, or -1.
func cursorLine(lines []string, colors *theme) int {
	return slices.IndexFunc(lines, func(line string) bool {
		return strings.HasPrefix(line, colors.key.Render(cursorMark))
	})
}

// clickGrid moves the cursor to a line of a table. It returns false when
// the line has no row.
func clickGrid(grid *table.Model, colors *theme, line int) bool {
	place := cursorLine(gridLines(grid), colors)
	row := grid.Cursor() + line - place

	if place < none || line < 1 || row < none || row >= len(grid.Rows()) {
		return false
	}

	grid.SetCursor(row)

	return true
}
