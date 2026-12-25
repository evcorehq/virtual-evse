// SPDX-License-Identifier: MIT

package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

// panel is a box with a title in its top border.
type panel struct {
	title string
	// note stands at the right of the top border, when it fits.
	note   string
	border color.Color
	lines  []string
}

// The left and right borders with their padding, and the top and bottom
// borders, in cells.
const (
	frameWidth  = 4
	frameHeight = 2
	corners     = 2
)

// render draws the panel. It cuts the lines that do not fit and fills the
// missing ones, so the result is always width by height cells.
func (p panel) render(colors *theme, width, height int) string {
	border := lipgloss.NewStyle().Foreground(p.border)
	side := border.Render("│")
	rows := make([]string, none, height)
	rows = append(rows, p.top(colors, border, width))

	for index := range height - frameHeight {
		line := ""
		if index < len(p.lines) {
			line = p.lines[index]
		}

		rows = append(rows, side+space+fit(line, width-frameWidth)+space+side)
	}

	rows = append(rows,
		border.Render("╰"+strings.Repeat("─", width-corners)+"╯"))

	return strings.Join(rows, "\n")
}

// top returns the top border with the title and the note in it.
func (p panel) top(colors *theme, border lipgloss.Style, width int) string {
	left := border.Render("╭─") + space + colors.strong.Render(p.title) + space
	right := border.Render("─╮")

	if p.note != "" {
		note := space + colors.faint.Render(p.note) + space
		if lipgloss.Width(left+note+right) < width {
			right = note + right
		}
	}

	filler := max(none, width-lipgloss.Width(left)-lipgloss.Width(right))

	return left + border.Render(strings.Repeat("─", filler)) + right
}

// bar returns a line with the background of the header and the footer.
func bar(line string, background color.Color) string {
	width := lipgloss.Width(line)
	canvas := lipgloss.NewCanvas(width, lipgloss.Height(line))
	canvas.Compose(lipgloss.NewLayer(line))

	for column := range width {
		cell := canvas.CellAt(column, none)
		if cell != nil && cell.Style.Bg == nil {
			cell.Style.Bg = background
		}
	}

	return canvas.Render()
}

// drawOver draws a panel in the middle of a screen.
func (p panel) drawOver(colors *theme, screen string, width int) string {
	const sides = 2

	screenWidth, screenHeight := lipgloss.Size(screen)
	width = min(width, screenWidth)
	height := min(len(p.lines)+frameHeight, screenHeight)
	canvas := lipgloss.NewCanvas(screenWidth, screenHeight)
	canvas.Compose(lipgloss.NewCompositor(
		lipgloss.NewLayer(screen),
		lipgloss.NewLayer(p.render(colors, width, height)).
			X((screenWidth-width)/sides).
			Y((screenHeight-height)/sides).
			Z(1),
	))

	return canvas.Render()
}
