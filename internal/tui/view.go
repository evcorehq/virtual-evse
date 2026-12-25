// SPDX-License-Identifier: MIT

package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/evcorehq/virtual-evse/fleet"
)

const (
	// minWidth and minHeight are the smallest terminal the screens fit.
	minWidth  = 80
	minHeight = 24
	// barsHeight is the height of the header and the footer.
	barsHeight = 2
	// windowWidth is the width of the form, the help and the question.
	windowWidth = 74
)

// View draws the screen.
func (m *Model) View() tea.View {
	view := tea.NewView(m.render())
	view.AltScreen = true
	view.WindowTitle = "virtual-evse"

	return view
}

// render returns the whole screen as text.
func (m *Model) render() string {
	if m.width < minWidth || m.height < minHeight {
		return fit("Make the terminal 80 by 24 or larger.", m.width)
	}

	screen := strings.Join([]string{
		bar(m.header(), m.colors.bar),
		m.body(m.height - barsHeight),
		bar(m.footer(), m.colors.bar),
	}, "\n")

	switch {
	case m.helping:
		return m.helpPanel().drawOver(&m.colors, screen, windowWidth)
	case m.question != nil:
		return m.questionPanel().drawOver(&m.colors, screen, windowWidth)
	case m.form != nil:
		return m.form.panel(&m.colors).
			drawOver(&m.colors, screen, windowWidth)
	default:
		return screen
	}
}

// body draws the screen between the header and the footer.
func (m *Model) body(height int) string {
	switch {
	case len(m.fleet.GetStations()) == none:
		return m.emptyPanel().render(&m.colors, m.width, height)
	case m.traffic != nil:
		return m.drawStation(height)
	default:
		return m.drawFleet(height)
	}
}

// emptyPanel tells why there is no fleet to show.
func (m *Model) emptyPanel() panel {
	line := m.colors.plain.Render("Asking the server.")

	switch {
	case m.lost != "":
		line = paint(m.colors.bad, "✕ "+m.lost)
	case m.asked:
		line = m.colors.plain.Render("No fleet runs. Press ") +
			m.colors.key.Render(m.keys.start.Help().Key) +
			m.colors.plain.Render(" to start one.")
	default:
	}

	return panel{
		title: "Fleet", note: "", border: m.colors.line,
		lines: []string{"", line},
	}
}

func (m *Model) questionPanel() panel {
	return panel{
		title: "Sure?", note: "y yes, any other key no",
		border: m.colors.waiting,
		lines:  []string{"", m.colors.strong.Render(m.question.text), ""},
	}
}

// header returns the counts, the speed, the seed and the server.
func (m *Model) header() string {
	left := space + m.colors.title.Render("⚡ virtual-evse") + gap
	if m.fleet != nil {
		left += m.counts()
	}

	link := paint(m.colors.good, "●")
	if m.lost != "" {
		link = paint(m.colors.bad, "✕ no answer from")
	}

	right := link + space + m.colors.faint.Render(clean(m.cfg.Server)) + space
	if m.fleet != nil {
		right = m.pace() + gap + right
	}

	return spread(left, right, m.width)
}

// pace returns the speed and the seed.
func (m *Model) pace() string {
	text := m.colors.strong.Render(fmt.Sprintf("%dx", m.fleet.GetSpeed()))
	if m.fleet.GetSeed() != none {
		text += m.colors.faint.Render("  seed ") + m.colors.plain.Render(
			strconv.FormatUint(m.fleet.GetSeed(), decimal))
	}

	return text
}

// counts returns the number of stations in each state that has any.
func (m *Model) counts() string {
	inState := map[fleet.State]int{}
	for _, one := range m.fleet.GetStations() {
		inState[fleet.State(one.GetState())]++
	}

	var parts []string

	for _, state := range []fleet.State{
		fleet.Waiting, fleet.Starting, fleet.Idle, fleet.Charging,
		fleet.Done, fleet.Failed,
	} {
		if inState[state] == none {
			continue
		}

		symbol, ink := m.colors.state(state)
		parts = append(parts, paint(ink, symbol)+space+
			m.colors.strong.Render(strconv.Itoa(inState[state]))+space+
			m.colors.faint.Render(string(state)))
	}

	return strings.Join(parts, gap)
}

// footer returns the keys that work now, and the last news at its right.
func (m *Model) footer() string {
	if m.command.Focused() {
		whom, _ := m.target()

		return fit(space+m.command.View()+m.colors.faint.Render("  on "+whom),
			m.width)
	}

	news := m.colors.plain.Render(m.notice.text)
	if m.notice.failed {
		news = paint(m.colors.bad, "✕ "+m.notice.text)
	}

	// The keys give way to the news. Help shows them all.
	keys := space + m.shortHelp()
	if m.notice.failed || lipgloss.Width(keys+news) >= m.width {
		keys = space + m.told(m.keys.help) + "   "

		return fit(keys+news, m.width)
	}

	return spread(keys, news+space, m.width)
}

// told returns a key with what it does.
func (m *Model) told(binding key.Binding) string {
	return m.colors.key.Render(binding.Help().Key) + space +
		m.colors.faint.Render(binding.Help().Desc)
}

// shortHelp returns the most used keys of the screen.
func (m *Model) shortHelp() string {
	keys := []key.Binding{m.keys.help, m.keys.quit}

	switch {
	case m.fleet == nil:
		keys = slices.Insert(keys, none, m.keys.start)
	case m.traffic != nil:
		keys = slices.Insert(keys, none,
			m.keys.back, m.keys.turn, m.keys.scroll)
	default:
		keys = slices.Insert(keys, none,
			m.keys.move, m.keys.open, m.keys.mark)
	}

	parts := make([]string, len(keys))

	for index := range keys {
		parts[index] = m.told(keys[index])
	}

	return strings.Join(parts, "   ")
}

// count returns a number as text.
func count(number int32) string { return strconv.Itoa(int(number)) }

// plural returns a number with its noun.
func plural(number int, noun string) string {
	if number == 1 {
		return "1 " + noun
	}

	return strconv.Itoa(number) + " " + noun + "s"
}
