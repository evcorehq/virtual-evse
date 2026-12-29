// SPDX-License-Identifier: MIT

package tui

import (
	"context"
	"maps"
	"slices"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/evcorehq/virtual-evse/fleet"
	"github.com/evcorehq/virtual-evse/script"
	"github.com/evcorehq/virtual-evse/vevseapi"
)

// Config is what the interface works with.
type Config struct {
	// Fleets and Stations are the API of the server.
	Fleets   vevseapi.FleetServiceClient
	Stations vevseapi.StationServiceClient
	// Server is the address that the header names.
	Server string
	// Fields are the fields of the form that starts a fleet.
	Fields []Field
	// Plan makes the plan of a fleet from the values of the fields, in
	// their order.
	Plan func(values []string) (*vevseapi.StartFleetRequest, error)
}

// notice is the last news about a call of the user.
type notice struct {
	text   string
	failed bool
}

// Model is the Bubble Tea model. Make one with [NewModel].
type Model struct {
	//nolint:containedctx // ends the calls when the program ends
	ctx context.Context
	cfg Config

	width, height int
	colors        theme
	keys          keyMap

	// fleet is the last known state, nil when no fleet runs.
	fleet *vevseapi.Fleet
	// asked is true once the server answered, and lost says why it does
	// not answer now.
	asked bool
	lost  string
	// machine tells what the machine can take, while no fleet runs.
	machine *vevseapi.GetMachineResponse
	notice  notice

	// focus is the pane that takes the keys, and side the side pane that
	// had it last. It tells what the main pane shows.
	focus, side pane
	isZoomed    bool

	// selected is the identity of the selected station.
	selected string
	marked   map[string]bool

	stations, events, answers table.Model
	// shown are the entries in the table of the events.
	shown []*vevseapi.FleetEntry

	help help.Model
	// spinner turns while a station starts.
	spinner   spinner.Model
	isTurning bool

	// watched is the station whose messages the main pane shows, and
	// traffic their stream once it is open.
	watched string
	traffic *traffic

	// form, menu, command and filter take the keys while they are open.
	form            *form
	menu            *menu
	command, filter textinput.Model
}

// NewModel returns a model that calls the server until ctx ends.
func NewModel(ctx context.Context, cfg Config) *Model {
	keys, colors := newKeyMap(), newTheme(true)
	command := textinput.New()
	command.Prompt = ": "
	command.Placeholder = "demand 10 1"
	command.ShowSuggestions = true
	command.SetSuggestions(keys.words())

	filter := textinput.New()
	filter.Prompt = "/ "

	return &Model{
		ctx: ctx, cfg: cfg,
		width: none, height: none, colors: colors,
		keys: keys, fleet: nil, asked: false, lost: "", machine: nil,
		notice: notice{text: "", failed: false},
		focus:  stationsPane, side: stationsPane, isZoomed: false,
		selected: "", marked: map[string]bool{},
		stations: newGrid(&colors, &keys), events: newGrid(&colors, &keys),
		shown:   nil,
		answers: newGrid(&colors, &keys), help: newHelp(&colors),
		spinner:   spinner.New(spinner.WithSpinner(spinner.MiniDot)),
		isTurning: false, watched: "", traffic: nil, form: nil, menu: nil,
		command: command, filter: filter,
	}
}

// Init asks for the state of the fleet and the background color.
func (m *Model) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, m.look(), tick())
}

// Update takes one message.
//
//nolint:ireturn // tea.Model asks for this signature
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.take(msg)
	m.layOut()

	return m, tea.Batch(cmd, m.watch())
}

// layOut gives the tables and the messages their size and content.
func (m *Model) layOut() {
	if m.isTooSmall() || m.fleet == nil {
		return
	}

	if m.place() < none {
		m.stations.SetCursor(none)
		m.selectStation()
	}

	for _, one := range m.boxes() {
		m.fill(one)
	}
}

// fill gives a pane its size and content.
func (m *Model) fill(one box) {
	width, height := one.width-frameWidth, one.height-frameHeight

	switch {
	case one.pane == stationsPane:
		m.fillStations(width, height)
	case one.pane == eventsPane:
		m.fillEvents(width, height)
	case one.pane == mainPane && m.side == fleetPane:
		m.fillAnswers(width, height)
	case one.pane == mainPane && m.traffic != nil:
		m.traffic.resize(width, height)
	default:
	}
}

func (m *Model) take(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tickMsg:
		return tea.Batch(tick(), m.look(), m.retry())
	case fleetMsg:
		m.setFleet(msg)

		return m.turnSpinner()
	case doneMsg:
		m.setNotice(msg)

		return m.look()
	case trafficMsg:
		return m.receive(msg)
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		m.setTheme(newTheme(msg.IsDark()))
	default:
		return m.takeInput(msg)
	}

	return nil
}

// takeInput takes the keys, the mouse, and what the open fields ask for.
func (m *Model) takeInput(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		return m.press(msg)
	case tea.MouseClickMsg:
		return m.point(msg)
	case tea.MouseWheelMsg:
		return m.point(msg)
	case spinner.TickMsg:
		return m.moveSpinner(msg)
	case watchMsg:
		return m.openWatched(msg)
	default:
		return m.passOn(msg)
	}
}

// setTheme changes the colors.
func (m *Model) setTheme(colors theme) {
	m.colors = colors
	m.stations = newGrid(&m.colors, &m.keys)
	m.events = newGrid(&m.colors, &m.keys)
	m.answers = newGrid(&m.colors, &m.keys)
	m.help = newHelp(&m.colors)

	if m.traffic != nil {
		m.traffic.paint(&m.colors)
	}
}

// turnSpinner starts the spinner when a station starts.
func (m *Model) turnSpinner() tea.Cmd {
	if m.isTurning || !m.isStarting() {
		return nil
	}

	m.isTurning = true

	return m.spinner.Tick
}

// moveSpinner shows the next frame, until no station starts any more.
func (m *Model) moveSpinner(msg spinner.TickMsg) tea.Cmd {
	m.isTurning = m.isStarting()
	if !m.isTurning {
		return nil
	}

	var cmd tea.Cmd

	m.spinner, cmd = m.spinner.Update(msg)

	return cmd
}

func (m *Model) isStarting() bool {
	return slices.ContainsFunc(m.fleet.GetStations(),
		func(one *vevseapi.FleetStation) bool {
			return one.GetState() == string(fleet.Starting)
		})
}

// passOn gives a message, such as the blink of a cursor or a pasted text,
// to the field that has the focus.
func (m *Model) passOn(msg tea.Msg) tea.Cmd {
	if m.form != nil {
		return m.form.pass(msg)
	}

	var command, filter tea.Cmd

	// A field without the focus takes nothing.
	m.command, command = m.command.Update(msg)
	m.filter, filter = m.filter.Update(msg)

	return tea.Batch(command, filter)
}

// retry opens the messages of a station again when they ended: it was not up
// yet, or it started again. The old messages stay until the new ones come.
func (m *Model) retry() tea.Cmd {
	if m.traffic == nil || !m.traffic.ended {
		return nil
	}

	before := m.traffic
	open := m.follow(before.stationID)
	m.traffic.keep(before)

	return open
}

// setFleet takes the state of the fleet.
func (m *Model) setFleet(msg fleetMsg) {
	if msg.err != nil && !isNoFleet(msg.err) {
		m.lost = reason(msg.err)

		return
	}

	// An open question names stations of the fleet that it was asked for.
	if !slices.EqualFunc(m.fleet.GetStations(), msg.fleet.GetStations(),
		func(before, now *vevseapi.FleetStation) bool {
			return before.GetStationId() == now.GetStationId()
		}) {
		m.menu = nil
	}

	m.asked, m.lost, m.fleet = true, "", msg.fleet
	m.machine = msg.machine

	m.dropMarks()
}

// dropMarks forgets the marks of stations that are not in the fleet. An
// action would count them, and could then go to every station.
func (m *Model) dropMarks() {
	known := map[string]bool{}
	for _, one := range m.fleet.GetStations() {
		known[one.GetStationId()] = true
	}

	maps.DeleteFunc(m.marked, func(stationID string, _ bool) bool {
		return !known[stationID]
	})
}

// setNotice tells how a call ended.
func (m *Model) setNotice(msg doneMsg) {
	m.notice = notice{text: "done: " + msg.text, failed: false}
	if msg.err != nil {
		m.notice = notice{
			text: msg.text + ": " + reason(msg.err), failed: true,
		}
	}
}

// press takes a key. An open window or field takes it first.
func (m *Model) press(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case msg.String() == interrupt:
		return tea.Quit
	case m.isTooSmall():
		return m.pressBlind(msg)
	case m.menu != nil:
		return m.pressMenu(msg)
	case m.form != nil:
		return m.pressForm(msg)
	case m.command.Focused():
		return m.pressCommand(msg)
	case m.filter.Focused():
		return m.pressFilter(msg)
	default:
		return m.pressCommands(msg)
	}
}

// pressBlind takes a key while the terminal is too small to show anything.
// Only the keys that leave work there.
func (m *Model) pressBlind(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.quit):
		return tea.Quit
	case !key.Matches(msg, m.keys.back):
	case m.menu != nil:
		m.menu = nil
	case m.form != nil:
		m.form = nil
	default:
	}

	return nil
}

// pressCommands takes a key while no window and no field is open.
func (m *Model) pressCommands(msg tea.KeyPressMsg) tea.Cmd {
	if key.Matches(msg, m.keys.menu) {
		m.openKeys()

		return nil
	}

	for _, one := range m.commands() {
		if key.Matches(msg, one.Binding) {
			return one.run()
		}
	}

	if m.fleet != nil && !m.pressPane(msg) {
		m.pressMove(msg)
	}

	return nil
}

// commands returns what the user can do now.
func (m *Model) commands() []choice {
	quit := choice{m.keys.quit, func() tea.Cmd { return tea.Quit }}

	switch {
	case !m.asked:
		return []choice{quit}
	case m.fleet == nil:
		return []choice{{m.keys.start, m.openForm}, quit}
	}

	choices := make([]choice, none, len(m.keys.acts))

	for _, one := range m.keys.acts {
		choices = append(choices, choice{one.Binding, func() tea.Cmd {
			return m.act(string(one.action))
		}})
	}

	speed := m.fleet.GetSpeed()

	return append(choices,
		choice{m.keys.command, m.command.Focus},
		choice{m.keys.mark, m.toggleMark},
		choice{m.keys.markAll, m.toggleAll},
		choice{m.keys.filter, m.openFilter},
		choice{m.keys.zoom, m.toggleZoom},
		choice{m.keys.faster, func() tea.Cmd {
			return m.setSpeed(speed + 1)
		}},
		choice{m.keys.slower, func() tea.Cmd {
			return m.setSpeed(speed - 1)
		}},
		choice{m.keys.stop, func() tea.Cmd {
			m.ask("Stop the fleet and all its stations?", m.stop)

			return nil
		}},
		quit)
}

func (m *Model) openForm() tea.Cmd {
	m.form = newForm(m.cfg.Fields, &m.colors)

	return m.form.Init()
}

func (m *Model) openFilter() tea.Cmd {
	m.goTo(stationsPane)

	return m.filter.Focus()
}

func (m *Model) toggleZoom() tea.Cmd {
	m.isZoomed = !m.isZoomed

	return nil
}

// act does an action on the target. It asks first before a reboot, and
// before any action on the whole fleet.
func (m *Model) act(action string) tea.Cmd {
	whom, stationIDs := m.target()
	run := func() tea.Cmd { return m.do(action, whom, stationIDs) }

	switch {
	case whom == "":
		m.notice = notice{text: "no station is selected", failed: true}

		return nil
	case len(stationIDs) > none && action != string(script.Reboot):
		return run()
	default:
		m.ask(action+" on "+whom+"?", run)

		return nil
	}
}

// target returns the stations that an action is for: the marked ones, or
// the selected one. No identity means all of them.
func (m *Model) target() (string, []string) {
	count := len(m.marked)

	switch {
	case count == none:
		return m.selected, []string{m.selected}
	case count == len(m.fleet.GetStations()):
		return "all stations", nil
	default:
		var stationIDs []string

		for _, one := range m.fleet.GetStations() {
			if m.marked[one.GetStationId()] {
				stationIDs = append(stationIDs, one.GetStationId())
			}
		}

		return plural(count, "station"), stationIDs
	}
}

// pressCommand takes a key of the field that takes any action.
func (m *Model) pressCommand(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case escape:
		m.command.Reset()
		m.command.Blur()

		return nil
	case enter:
	default:
		return m.passOn(msg)
	}

	text := m.command.Value()
	m.command.Reset()
	m.command.Blur()

	step, err := script.ParseStep(text)
	if err != nil {
		m.notice = notice{text: reason(err), failed: true}

		return nil
	}

	return m.act(step.String())
}

// pressFilter takes a key of the field that filters the stations.
func (m *Model) pressFilter(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case escape:
		m.filter.Reset()
		m.filter.Blur()
	case enter:
		m.filter.Blur()
	default:
		return m.passOn(msg)
	}

	return nil
}
