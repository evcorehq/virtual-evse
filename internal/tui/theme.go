// SPDX-License-Identifier: MIT

package tui

import (
	"image/color"

	"charm.land/lipgloss/v2"
	"github.com/evcorehq/virtual-evse/fleet"
)

// theme holds the colors, which are those of tcsms. Every
// state also has a symbol and a name, so color is never the only signal.
type theme struct {
	text, dim, line, accent, bar     color.Color
	chosen                           color.Color
	good, busy, waiting, bad, off    color.Color
	strong, plain, faint, title, key lipgloss.Style
}

// newTheme returns the colors for a dark or a light terminal.
func newTheme(isDark bool) theme {
	pick := lipgloss.LightDark(isDark)
	hex := func(light, dark string) color.Color {
		return pick(lipgloss.Color(light), lipgloss.Color(dark))
	}

	colors := theme{
		text:    hex("#1b2333", "#d5dcea"),
		dim:     hex("#5b667c", "#7f8ca6"),
		line:    hex("#b9c2d3", "#33405a"),
		accent:  hex("#00707c", "#5fd7e0"),
		bar:     hex("#e8ecf4", "#141c2b"),
		chosen:  hex("#cfe6ea", "#1c3a48"),
		good:    hex("#0f7a55", "#2fa57c"),
		busy:    hex("#1f63d6", "#4c9dff"),
		waiting: hex("#8f5d00", "#c98f2b"),
		bad:     hex("#c02a29", "#e5504f"),
		off:     hex("#77829a", "#66728a"),
		strong:  lipgloss.NewStyle(),
		plain:   lipgloss.NewStyle(),
		faint:   lipgloss.NewStyle(),
		title:   lipgloss.NewStyle(),
		key:     lipgloss.NewStyle(),
	}

	colors.plain = colors.plain.Foreground(colors.text)
	colors.strong = colors.plain.Bold(true)
	colors.faint = colors.faint.Foreground(colors.dim)
	colors.title = colors.title.Foreground(colors.accent).Bold(true)
	colors.key = colors.title

	return colors
}

// paint returns text in a color.
func paint(ink color.Color, text string) string {
	return lipgloss.NewStyle().Foreground(ink).Render(text)
}

// The states of a station outside the fleet, besides [fleet.Starting].
const (
	single    fleet.State = "running"
	rebooting fleet.State = "rebooting"
	stuck     fleet.State = "stuck"
)

// state returns the symbol and the color of a station's state.
func (t *theme) state(state fleet.State) (string, color.Color) {
	switch state {
	case fleet.Starting, rebooting:
		return "◐", t.waiting
	case fleet.Idle, single:
		return "○", t.good
	case fleet.Charging:
		return "▶", t.busy
	case fleet.Done:
		return "●", t.good
	case fleet.Failed, stuck:
		return "✕", t.bad
	case fleet.Stopped:
		return "■", t.bad
	case fleet.Waiting:
		fallthrough
	default:
		return "·", t.off
	}
}
