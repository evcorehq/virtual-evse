// SPDX-License-Identifier: MIT

package tui

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/evcorehq/virtual-evse/fault"
	"github.com/evcorehq/virtual-evse/script"
	"github.com/evcorehq/virtual-evse/station"
	"github.com/evcorehq/virtual-evse/vevseapi"
)

// The marks before an action that is on or off, such as a fault.
const (
	markOn  = "●"
	markOff = "○"
)

// errOtherFleet ends an action whose fleet was replaced while it waited.
var errOtherFleet = errors.New("another fleet runs now")

// aboutHeight is the room under the actions, for what the chosen one does.
const aboutHeight = 4

// deed is a line of the list of actions: something that happens at a
// charger, or the title of a group.
type deed struct {
	name string
	// key tells it from the others, also when its name changes.
	key string
	// about says what happens.
	about string
	// lines are the script that does it. A title has none.
	lines []string
	// mark tells whether it is on now, or is empty.
	mark string
	// run does what no script can do, in place of lines.
	run func() tea.Cmd
}

func (d *deed) isTitle() bool { return len(d.lines) == none && d.run == nil }

// steps returns the script. The lines are right, as a test checks.
func (d *deed) steps() script.Script {
	steps, _ := script.Parse(strings.NewReader(strings.Join(d.lines, "\n")))

	return steps
}

// title returns the line that starts a group.
func title(name string) deed {
	return deed{
		name: name, key: name, about: "", lines: nil, mark: "", run: nil,
	}
}

func does(name, about string, lines ...string) deed {
	return deed{
		name: name, key: name, about: about, lines: lines, mark: "", run: nil,
	}
}

// conditions are the faults and the network of a station.
type conditions struct {
	stationID string
	faults    []*vevseapi.ActiveFault
	// network is nil for a station without a relay.
	network *vevseapi.GetNetworkResponse
}

// askConditions asks how the station is that the list of actions is for.
func (m *Model) askConditions(
	ctx context.Context, stationID string,
) conditions {
	// An older server does not know these calls, and a station that starts
	// has no answer yet.
	list, _ := m.cfg.Stations.ListFaults(ctx,
		&vevseapi.ListFaultsRequest{StationId: stationID})

	network, err := m.cfg.Stations.GetNetwork(ctx,
		&vevseapi.GetNetworkRequest{StationId: stationID})
	if err != nil {
		network = nil
	}

	return conditions{
		stationID: stationID, faults: list.GetFaults(), network: network,
	}
}

// deeds returns the list of actions for the selected station.
func (m *Model) deeds() []deed {
	return slices.Concat(sessionDeeds(), carDeeds(), m.cardDeeds(),
		m.powerDeeds(), m.networkDeeds(), m.faultDeeds())
}

func sessionDeeds() []deed {
	const (
		card   = string(script.Token)
		plug   = string(script.PlugIn)
		unplug = string(script.Unplug)
		// moment is the time to stop the charge before the next step.
		moment = "wait 3s"
	)

	return []deed{
		title("Session"),
		does("Start: plug in, show the card",
			"the car comes, and then the driver shows the card", plug, card),
		does("Start: show the card, plug in",
			"the driver shows the card first", card, plug),
		does("Stop, the cable stays in",
			"the driver shows the same card, and the car stays", card),
		does("Stop and leave",
			"the driver shows the same card, and the car leaves",
			card, moment, unplug),
		does("Stop, the cable stays locked",
			"the driver stops, but the lock does not open",
			card, moment, "fault "+string(fault.LockStuck)),
		does("Leave without stopping",
			"the car leaves in the middle of the charge", unplug),
	}
}

func carDeeds() []deed {
	return []deed{
		title("Car"),
		does("Plug in", "the cable goes in, without a card",
			string(script.PlugIn)),
		does("Unplug", "the cable comes out", string(script.Unplug)),
		does("Stop taking power", "the car pauses, as with a full battery",
			string(script.Pause)),
		does("Take power again", "the car goes on", string(script.Resume)),
		does("Draw 6 A on one phase", "the car takes little power",
			"demand 6 1"),
		does("Draw 16 A on three phases", "the car takes more power",
			"demand 16 3"),
		does("Leak current to earth",
			"the car has a fault, and the station cuts the power",
			string(script.CarFault)),
	}
}

// cardDeeds has the last card and those that the user named.
func (m *Model) cardDeeds() []deed {
	const same = "the driver shows this card, again or for the first time"

	show := does("Show the card", same, string(script.Token))
	if m.token.Token != "" && m.isSingle(m.selected) {
		show.name += space + clean(m.token.Token)
	}

	const ownLines = 3

	deeds := append(make([]deed, none, len(m.cfg.Named)+ownLines),
		title("Card"),
		show,
		deed{
			name: "Show another card…", key: "another card",
			about: "type the ID of the card",
			lines: nil, mark: "", run: func() tea.Cmd {
				return m.askToken(func() tea.Cmd { return m.act(m.token) })
			},
		})

	for _, one := range m.cfg.Named {
		deeds = append(deeds, does("Show the card: "+one.Name,
			"the CSMS decides what this card may do",
			string(script.Token)+space+one.Card))
	}

	return deeds
}

func (m *Model) powerDeeds() []deed {
	return []deed{
		title("Power"),
		does("Crash or power cut, and boot",
			"the station loses its power at once, and starts again",
			string(script.Reboot)),
		{
			name: "Stop the station", key: "stop the station",
			about: "the station goes away",
			lines: nil, mark: "", run: m.askOff,
		},
	}
}

// networkDeeds has one mark that is on, as only one of them can be.
func (m *Model) networkDeeds() []deed {
	const (
		slow     = "delay=2s"
		verySlow = "delay=8s rate=200"
		unstable = "break-every=20s"
		silent   = "silent"
		degrade  = string(script.NetworkDegrade) + space
	)

	deeds := []deed{
		title("Network"),
		does("Good", "the network works", string(script.NetworkUp)),
		does("Slow", "each message needs 2 seconds", degrade+slow),
		does("Very slow", "8 seconds, and 200 bytes per second",
			degrade+verySlow),
		does("Unstable", "the connection breaks about every 20 seconds",
			degrade+unstable),
		does("Silent", "the connection stays, but nothing gets through",
			degrade+silent),
		does("Disconnected", "the connection is cut",
			string(script.NetworkDown)),
	}

	if m.isSingle(m.selected) && !m.known[m.selected].GetRelay() {
		deeds[none].name += " (needs a start with relay)"
	}

	if m.now.stationID == m.selected && m.now.network != nil {
		markNow(deeds[1:], networkStep(m.now.network))
	}

	return deeds
}

// markNow marks the one that has the step.
func markNow(deeds []deed, step string) {
	for index := range deeds {
		deeds[index].mark = markOff
		if deeds[index].steps()[none].String() == step {
			deeds[index].mark = markOn
		}
	}
}

// networkStep returns the step that makes a network as this one.
func networkStep(now *vevseapi.GetNetworkResponse) string {
	network := station.Network{
		Delay:          now.GetDelay().AsDuration(),
		BytesPerSecond: int(now.GetBytesPerSecond()),
		BreakEvery:     now.GetBreakEvery().AsDuration(),
		IsSilent:       now.GetSilent(),
	}

	switch {
	case now.GetDown():
		return string(script.NetworkDown)
	case network.Validate() != nil:
		return string(script.NetworkUp)
	default:
		return string(script.NetworkDegrade) + space +
			strings.Join(script.Problems(network), space)
	}
}

// faultDeeds has the faults. Each one that is on goes off with it.
func (m *Model) faultDeeds() []deed {
	const ownLines = 2

	all := fault.All()
	deeds := append(make([]deed, none, len(all)+ownLines),
		title("Faults"),
		does("Clear all faults", "the station works again",
			string(script.ClearFault)))

	for _, one := range all {
		made := does(string(one), one.About(),
			string(script.Fault)+space+string(one))
		made.mark = markOff

		if m.hasFault(one) {
			made.mark = markOn
			made.lines = []string{
				string(script.ClearFault) + space + string(one),
			}
		}

		deeds = append(deeds, made)
	}

	return deeds
}

func (m *Model) hasFault(kind fault.Fault) bool {
	evse := firstEVSE // the one that a fleet uses
	if m.isSingle(m.selected) {
		evse = m.evseOf(m.selected)
	}

	return m.now.stationID == m.selected && slices.ContainsFunc(m.now.faults,
		func(one *vevseapi.ActiveFault) bool {
			return int(one.GetEvse()) == evse &&
				one.GetFault() == string(kind)
		})
}

// openActions shows the list of actions, next to the messages.
func (m *Model) openActions() tea.Cmd {
	if m.side != actionsPane {
		m.picked = nil
	}

	m.goTo(actionsPane)

	return m.look()
}

// fillActions brings the list of actions up to date.
func (m *Model) fillActions(width, height int) {
	const titleRow = 1

	deeds := m.deeds()
	rows := make([]table.Row, len(deeds))

	for index, one := range deeds {
		if one.isTitle() {
			rows[index] = table.Row{space, m.colors.title.Render(one.name)}

			continue
		}

		ink := m.colors.faint
		if one.mark == markOn {
			ink = m.colors.key
		}

		rows[index] = table.Row{space, fit(
			m.colors.key.Render(m.turnOf(one.key)), 1) + space +
			fit(ink.Render(one.mark), 1) + space +
			m.colors.plain.Render(one.name)}
	}

	setGrid(&m.actions, width, height-aboutHeight+titleRow, []table.Column{
		{Title: "", Width: 1}, {Title: "", Width: none},
	}, rows)
	m.leaveTitle(1)
}

// turnOf returns the place of an action among the picked ones.
func (m *Model) turnOf(id string) string {
	place := slices.Index(m.picked, id)
	if place < none {
		return ""
	}

	return strconv.Itoa(place + 1)
}

// leaveTitle moves the cursor on, down or up, when it is on a title.
func (m *Model) leaveTitle(step int) {
	deeds := m.deeds()

	place := rowOf(&m.actions, len(deeds))
	if !deeds[place].isTitle() {
		return
	}

	if place == none {
		step = 1 // the first line is a title
	}

	m.actions.SetCursor(place + step)
}

// moveActions moves the cursor with a key.
func (m *Model) moveActions(msg tea.KeyPressMsg) {
	before := m.actions.Cursor()
	m.actions, _ = m.actions.Update(msg) // it has no commands

	if m.actions.Cursor() < before {
		m.leaveTitle(-1)
	}

	m.leaveTitle(1)
}

// pressAction takes the keys that pick and do actions. It returns false for
// any other key.
func (m *Model) pressAction(msg tea.KeyPressMsg) (tea.Cmd, bool) {
	switch {
	case m.focus != actionsPane || m.isEmpty():
		return nil, false
	case key.Matches(msg, m.keys.mark):
		m.pick()

		return nil, true
	case key.Matches(msg, m.keys.open):
		return m.doPicked(), true
	default:
		return nil, false
	}
}

// chosen returns the action under the cursor.
func (m *Model) chosen() deed {
	deeds := m.deeds()

	return deeds[rowOf(&m.actions, len(deeds))]
}

// pick adds the action under the cursor to those that run together, or takes
// it out again.
func (m *Model) pick() {
	const most = 9 // the turn has one cell

	one := m.chosen()

	place := slices.Index(m.picked, one.key)

	switch {
	case place >= none:
		m.picked = slices.Delete(m.picked, place, place+1)
	case one.run != nil:
		_ = m.refuse("this one runs alone, with enter")
	case len(m.picked) == most:
		_ = m.refuse("nine actions at most")
	default:
		m.picked = append(m.picked, one.key)
	}
}

// doPicked does the picked actions in their order, or the one under the
// cursor when none is picked.
func (m *Model) doPicked() tea.Cmd {
	if len(m.picked) == none {
		return m.doDeed(m.chosen())
	}

	deeds := m.deeds()
	picked := m.picked
	m.picked = nil

	var names, lines []string

	for _, id := range picked {
		place := slices.IndexFunc(deeds, func(one deed) bool {
			return one.key == id
		})
		if place < none {
			return m.refuse(id + " is not possible any more")
		}

		names = append(names, deeds[place].name)
		lines = append(lines, deeds[place].lines...)
	}

	return m.doDeed(does(strings.Join(names, ", "), "", lines...))
}

// doDeed does an action of the list on the target.
func (m *Model) doDeed(one deed) tea.Cmd {
	if one.run != nil {
		return one.run()
	}

	name := one.name
	if one.mark != "" { // it can start and end, so its name says too little
		name = strings.Join(one.lines, ", ")
	}

	return m.actAll(name, one.steps())
}

// actAll does steps one after the other. As [Model.act], it asks first when
// that is wise.
func (m *Model) actAll(name string, steps script.Script) tea.Cmd {
	whom := m.target()
	run := func() tea.Cmd { return m.doAll(name, steps, whom) }

	switch {
	case whom.name == "":
		return m.refuse("no station is selected")
	case !m.hasCards(steps, whom):
		return m.askToken(func() tea.Cmd { return m.actAll(name, steps) })
	case whom.isAll || slices.ContainsFunc(steps, func(one script.Step) bool {
		return one.Action == script.Reboot
	}):
		m.ask(name+" on "+whom.name+"?", run)

		return nil
	default:
		return run()
	}
}

// hasCards tells whether every step for a card has one. A step without its own
// takes the last card, also that of a step before it.
func (m *Model) hasCards(steps script.Script, whom target) bool {
	first := slices.IndexFunc(steps, func(one script.Step) bool {
		return one.Action == script.Token
	})

	return len(whom.singles) == none || m.token.Token != "" ||
		first < none || steps[first].Token != ""
}

func (m *Model) doAll(
	name string, steps script.Script, whom target,
) tea.Cmd {
	calls := make([]func(context.Context) error, len(steps))
	for index, step := range steps {
		if step.Token != "" {
			m.token = step // the next step without a card shows it again
		}

		calls[index] = m.calling(step, whom)
		if step.Action == script.Wait {
			calls[index] = m.waitWith(whom, step.Duration)
		}
	}

	return m.call(name+" on "+whom.name, inOrder(calls))
}

// inOrder runs calls one after the other, until one fails.
func inOrder(
	calls []func(context.Context) error,
) func(context.Context) error {
	return func(ctx context.Context) error {
		for _, call := range calls {
			err := call(ctx)
			if err != nil {
				return err
			}
		}

		return nil
	}
}

// waitWith returns a call that waits. It fails when another fleet runs after
// it, so that the next step does not reach the stations of that one.
func (m *Model) waitWith(
	whom target, duration time.Duration,
) func(context.Context) error {
	wait := waitFor(duration)
	if len(whom.fleet) == none {
		return wait
	}

	started := m.fleet.GetStarted().AsTime()

	return func(ctx context.Context) error {
		err := wait(ctx)
		if err != nil {
			return err
		}

		now, err := m.cfg.Fleets.GetFleet(ctx, &vevseapi.GetFleetRequest{})
		if err != nil {
			return err //nolint:wrapcheck // reason reads the gRPC status
		}

		if !now.GetFleet().GetStarted().AsTime().Equal(started) {
			return errOtherFleet
		}

		return nil
	}
}

// waitFor returns a call that waits.
func waitFor(duration time.Duration) func(context.Context) error {
	return func(ctx context.Context) error {
		select {
		case <-time.After(duration):
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// actionsPanel shows the list of actions, and what the chosen one does.
func (m *Model) actionsPanel(width int) panel {
	one := m.chosen()
	inside := width - frameWidth
	line := m.colors.faint.Render(strings.Repeat("─", inside))
	about := lipgloss.NewStyle().Width(inside).Render(one.about)

	lines := slices.Concat(gridLines(&m.actions)[1:], []string{line},
		linesOf(m.colors.plain.Render(about)))

	if len(one.lines) > none {
		lines = append(lines, m.colors.faint.Render(
			"script: "+strings.Join(one.lines, ", ")))
	}

	note := "enter does it"
	if len(m.picked) > none {
		note = "enter does " + strconv.Itoa(len(m.picked))
	}

	return panel{
		title: "Actions", note: note, border: m.colors.line, lines: lines,
	}
}

// clickAction does the action under the pointer, as a button.
func (m *Model) clickAction(line int) tea.Cmd {
	deeds := m.deeds()
	before := m.actions.Cursor()

	// What the action does stands under the list.
	isUnder := line+1 >= len(gridLines(&m.actions))
	if isUnder || !clickGrid(&m.actions, &m.colors, line+1) {
		return nil
	}

	one := deeds[m.actions.Cursor()]
	if one.isTitle() {
		m.actions.SetCursor(before)

		return nil
	}

	return m.doDeed(one)
}
