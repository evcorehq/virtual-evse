// SPDX-License-Identifier: MIT

package tui

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/evcorehq/virtual-evse/fleet"
	"github.com/evcorehq/virtual-evse/vevseapi"
)

const (
	// minWidth and minHeight are the smallest terminal the screens fit.
	minWidth  = 80
	minHeight = 24
	// barsHeight is the height of the header and the footer.
	barsHeight = 2
	// windowWidth is the width of the form and the menu.
	windowWidth = 74
)

// View draws the screen.
func (m *Model) View() tea.View {
	view := tea.NewView(m.render())
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	view.WindowTitle = "virtual-evse"

	return view
}

// isTooSmall says whether the panes do not fit the terminal.
func (m *Model) isTooSmall() bool {
	return m.width < minWidth || m.height < minHeight
}

// render returns the whole screen as text.
func (m *Model) render() string {
	if m.isTooSmall() {
		return fit("Make the terminal 80 by 24 or larger.", m.width)
	}

	return m.layers().Render()
}

// layers returns the bars, the panes and the open window. The mouse finds
// its target with them.
func (m *Model) layers() *lipgloss.Compositor {
	bottom := m.height - 1
	screen := lipgloss.NewCompositor(
		lipgloss.NewLayer(bar(m.header(), m.colors.bar)),
		lipgloss.NewLayer(bar(m.footer(), m.colors.bar)).
			ID(footerLayer).Y(bottom),
	)

	if m.isEmpty() {
		screen.AddLayers(lipgloss.NewLayer(m.emptyPanel().
			render(&m.colors, m.width, m.height-barsHeight)).Y(1))
	} else {
		for _, one := range m.boxes() {
			screen.AddLayers(m.draw(one))
		}
	}

	switch {
	case m.menu != nil:
		screen.AddLayers(m.window(m.menu.panel(&m.colors), m.menu.width))
	case m.form != nil:
		screen.AddLayers(m.window(m.form.panel(&m.colors), windowWidth))
	default:
	}

	return screen
}

// draw returns a pane as a layer.
func (m *Model) draw(one box) *lipgloss.Layer {
	var drawn panel

	switch one.pane {
	case fleetPane:
		drawn = m.fleetPanel(one.width)
	case stationsPane:
		drawn = m.stationsPanel()
	case eventsPane:
		drawn = m.eventsPanel()
	case actionsPane:
		drawn = m.actionsPanel(one.width)
	case detailPane:
		drawn = m.detailPanel()
	case mainPane:
		drawn = m.messagesPanel()
		if m.side == fleetPane {
			drawn = m.answersPanel()
		}
	default:
	}

	if one.pane == m.focus {
		drawn.border = m.colors.accent
		drawn.lines = highlight(drawn.lines, &m.colors)
	}

	return lipgloss.NewLayer(
		drawn.render(&m.colors, one.width, one.height)).
		ID(one.pane.name()).X(one.x).Y(one.y)
}

// window returns a panel as a layer in the middle of the screen.
func (m *Model) window(drawn panel, width int) *lipgloss.Layer {
	const sides = 2

	height := min(len(drawn.lines)+frameHeight, m.height)

	return lipgloss.NewLayer(
		drawn.render(&m.colors, width, height)).
		ID(windowLayer).X((m.width - width) / sides).
		Y((m.height - height) / sides).Z(1)
}

// emptyPanel tells why there is no station to show.
func (m *Model) emptyPanel() panel {
	lines := []string{m.colors.plain.Render("Asking the server.")}

	switch {
	case m.lost != "":
		lines = []string{paint(m.colors.bad, "✕ "+m.lost)}
	case m.asked:
		lines = append([]string{
			m.colors.plain.Render("No station runs. Press ") +
				m.colors.key.Render(m.keys.station.Help().Key) +
				m.colors.plain.Render(" to start one, or ") +
				m.colors.key.Render(m.keys.start.Help().Key) +
				m.colors.plain.Render(" to start a fleet."), "",
		}, m.safeLines()...)
	default:
	}

	return panel{
		title: "Stations", note: "", border: m.colors.line,
		lines: append([]string{""}, lines...),
	}
}

// safeLines tells how many stations the machine can take, when the server
// knows.
func (m *Model) safeLines() []string {
	if m.machine.GetMachine() == nil {
		return nil
	}

	return []string{
		m.colors.plain.Render(canTake(m.machine)),
		m.colors.faint.Render(sizeText(m.machine.GetMachine())),
	}
}

// canTake returns how many more stations the machine can run.
func canTake(now *vevseapi.GetMachineResponse) string {
	return fmt.Sprintf("This machine can take %s now.",
		plural(int(now.GetSafeStations()), "station"))
}

// sizeText returns the size and the load of the machine.
func sizeText(now *vevseapi.Machine) string {
	return fmt.Sprintf("%d CPUs, %s", now.GetCpus(), loadText(now))
}

// loadText returns how busy the machine is.
func loadText(now *vevseapi.Machine) string {
	const gigabyte = 1 << 30

	return fmt.Sprintf("CPU %d%%, %.1f GB free", now.GetCpuPercent(),
		float64(now.GetFreeBytes())/gigabyte)
}

// header returns the counts, the speed, the seed and the server.
func (m *Model) header() string {
	left := space + m.colors.title.Render("⚡ virtual-evse") + gap
	if !m.isEmpty() {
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
	for _, one := range m.all() {
		inState[fleet.State(one.GetState())]++
	}

	var parts []string

	for _, state := range []fleet.State{
		fleet.Waiting, fleet.Starting, rebooting, single, fleet.Idle,
		fleet.Charging, fleet.Done, fleet.Failed, stuck, fleet.Stopped,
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
	switch {
	case m.command.Focused():
		return fit(space+m.command.View()+gap+
			m.colors.faint.Render("on "+m.target().name)+gap+
			m.help.ShortHelpView([]key.Binding{m.keys.complete}), m.width)
	case m.filter.Focused():
		return fit(space+m.filter.View()+gap+m.colors.faint.Render(
			"enter keeps the filter, esc removes it"), m.width)
	}

	news := m.colors.plain.Render(m.notice.text)
	if m.notice.failed {
		news = paint(m.colors.bad, "✕ "+m.notice.text)
	}

	// The keys give way to the news. The menu shows them all.
	keys := space + m.help.ShortHelpView(m.shortHelp())
	if m.notice.failed || lipgloss.Width(keys+news) >= m.width {
		keys = space + m.help.ShortHelpView(
			[]key.Binding{m.keys.menu}) + "   "

		return fit(keys+news, m.width)
	}

	return spread(keys, news+space, m.width)
}

// shortHelp returns the most used keys.
func (m *Model) shortHelp() []key.Binding {
	switch {
	case m.isEmpty():
		return []key.Binding{m.keys.station, m.keys.start, m.keys.menu}
	case m.focus == actionsPane:
		return []key.Binding{
			m.keys.move, m.keys.pick, m.keys.do, m.keys.back, m.keys.menu,
		}
	case m.focus == mainPane:
		return []key.Binding{m.keys.move, m.keys.back, m.keys.menu}
	default:
		return []key.Binding{
			m.keys.move, m.keys.open, m.keys.act, m.keys.menu,
		}
	}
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
