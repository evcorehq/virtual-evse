// SPDX-License-Identifier: MIT

package tui

import (
	"strconv"
	"strings"
	"time"
	"unicode"

	"charm.land/lipgloss/v2"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	none    = 0
	decimal = 10
	space   = " "
	gap     = "  "
)

// clean returns text without the characters that change the terminal and do
// not show: control characters, escape sequences, and the format
// characters that reorder a line. A CSMS chooses some of the texts.
func clean(text string) string {
	return strings.Map(func(letter rune) rune {
		if !unicode.IsPrint(letter) {
			return unicode.ReplacementChar
		}

		return letter
	}, text)
}

// fit returns one line of text that is exactly width cells wide: it cuts a
// longer line and fills a shorter one with spaces.
func fit(line string, width int) string {
	if width <= none {
		return ""
	}

	line = lipgloss.NewStyle().Inline(true).MaxWidth(width).Render(line)

	return line + strings.Repeat(space, max(none, width-lipgloss.Width(line)))
}

// spread returns a line of width cells with left at its start and right at
// its end. When both do not fit, right stays whole.
func spread(left, right string, width int) string {
	room := width - lipgloss.Width(right)
	if room <= none {
		return fit(right, width)
	}

	return fit(left, room) + right
}

// clock returns the local time of day.
func clock(at *timestamppb.Timestamp) string {
	//nolint:gosmopolitan // the user reads the time of their own clock
	return at.AsTime().Local().Format(time.TimeOnly)
}

// millis returns a duration in whole milliseconds.
func millis(took time.Duration) string {
	return strconv.FormatInt(took.Milliseconds(), decimal) + " ms"
}

// columns returns cells beside each other, each as wide as its column.
func columns(widths []int, cells ...string) string {
	var line strings.Builder

	for index, cell := range cells {
		if index < len(widths) {
			cell = fit(cell, widths[index])
		}

		line.WriteString(cell)
	}

	return line.String()
}
