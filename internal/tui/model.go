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
	// Version is the version of this program.
	Version string
	// Fleet is the form that starts a fleet, and Station the one that starts
	// a single station.
	Fleet   Form[*vevseapi.StartFleetRequest]
	Station Form[*vevseapi.StartStationRequest]
	// Script is the form that runs a script on a station. Its field for the
	// EVSE has the label [EVSELabel].
	Script Form[Run]
	// Cards is the form that lists the stations and cards of a fleet, one
	// per line.
	Cards Form[[]string]
	// CA is the form that writes a test CA. Its result names the files.
	CA Form[[]string]
	// Status returns the state of a fleet as text, and Summary that of a
	// fleet that stopped.
	Status, Summary func(*vevseapi.Fleet) string
	// Named are the cards that the list of actions offers by name.
	Named []NamedCard
}

// NamedCard is a card that the CSMS knows in some way, such as an expired one.
type NamedCard struct {
	Name string
	// Card is the ID, and after a space its type if it has another one than
	// ISO14443.
	Card string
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
	// singles are the stations outside the fleet, and known tells more about
	// every station of the server, by identity.
	singles []*vevseapi.FleetStation
	known   map[string]*vevseapi.StationInfo
	// evses are the EVSEs that the user chose, by station. The others have
	// the first one.
	evses map[string]int
	// runs are the scripts that run on a station, by identity.
	runs map[string]*running
	// token is the last card that the user showed at a single station.
	token script.Step
	// started is a new station that the cursor goes to once it is there.
	started string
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

	stations, events, answers, actions table.Model
	// picked are the keys of the actions that run together, in their order.
	picked []string
	// now tells the faults and the network of the station for the actions.
	now conditions
	// then goes on with an action once the user typed a card.
	then func() tea.Cmd
	// aim is the target of the field that takes any action.
	aim target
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
	// showsSession is true while the main pane shows the session events of
	// the station in place of its messages.
	showsSession bool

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
		keys: keys, fleet: nil, singles: nil,
		known: map[string]*vevseapi.StationInfo{}, evses: map[string]int{},
		runs: map[string]*running{}, token: noStep(), started: "",
		asked: false, lost: "", machine: nil,
		notice: notice{text: "", failed: false},
		focus:  stationsPane, side: stationsPane, isZoomed: false,
		selected: "", marked: map[string]bool{},
		stations: newGrid(&colors, &keys), events: newGrid(&colors, &keys),
		shown:   nil,
		answers: newGrid(&colors, &keys),
		actions: newGrid(&colors, &keys), picked: nil,
		now:  conditions{stationID: "", faults: nil, network: nil},
		then: nil, help: newHelp(&colors),
		spinner:   spinner.New(spinner.WithSpinner(spinner.MiniDot)),
		isTurning: false, watched: "", traffic: nil, showsSession: false,
		form: nil, menu: nil,
		command: command, filter: filter,
		aim: target{
			name: "", fleet: nil, singles: nil, evses: nil,
			isFleet: false, isAll: false,
		},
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
	if m.isTooSmall() || m.isEmpty() {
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
	case one.pane == actionsPane:
		m.fillActions(width, height)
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
	case stepMsg:
		return m.follows(msg)
	case trafficMsg:
		return m.receive(msg)
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resizeMenu()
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
	m.actions = newGrid(&m.colors, &m.keys)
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
	return slices.ContainsFunc(m.all(),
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

// setFleet takes the state of the fleet and of the other stations.
func (m *Model) setFleet(msg fleetMsg) {
	if msg.err != nil && !isNoFleet(msg.err) {
		m.lost = reason(msg.err)

		return
	}

	before, inFleet := m.all(), len(m.fleet.GetStations())
	evses := len(m.evses)
	m.asked, m.lost, m.fleet = true, "", msg.fleet
	m.machine, m.now = msg.machine, msg.now
	m.setSingles(msg.stations)

	// An open question names the stations that it was asked for. Those of the
	// fleet come first, so their number tells when one joined or left it. A
	// station that lost its EVSE is another one for an action, too.
	isSame := inFleet == len(m.fleet.GetStations()) &&
		evses == len(m.evses) &&
		slices.EqualFunc(before, m.all(),
			func(before, now *vevseapi.FleetStation) bool {
				return before.GetStationId() == now.GetStationId()
			})
	if m.menu != nil && !m.menu.isText && !isSame {
		m.menu = nil
	}

	m.dropMarks()
}

// dropMarks forgets the marks of stations that are gone. An action would
// count them, and could then go to every station.
func (m *Model) dropMarks() {
	known := map[string]bool{}
	for _, one := range m.all() {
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

		return
	}

	if msg.lines != nil {
		m.openText(msg.text, msg.lines)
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

	if cmd, isTaken := m.pressAction(msg); isTaken {
		return cmd
	}

	for _, one := range m.commands() {
		if key.Matches(msg, one.Binding) {
			return one.run()
		}
	}

	if !m.isEmpty() && !m.pressPane(msg) {
		m.pressMove(msg)
	}

	return nil
}

// commands returns what the user can do now.
func (m *Model) commands() []choice {
	quit := choice{m.keys.quit, func() tea.Cmd { return tea.Quit }}

	if !m.asked {
		return []choice{quit}
	}

	var choices []choice
	if !m.isEmpty() {
		choices = m.stationCommands()
	}

	choices = append(choices, choice{m.keys.station, m.openStation})
	if m.fleet == nil {
		choices = append(choices, choice{m.startKey(), m.openFleet})
	} else {
		choices = append(choices, m.fleetCommands()...)
	}

	return append(choices, choice{m.keys.cards, m.openCards},
		choice{m.keys.ca, m.openCA},
		choice{m.keys.machine, m.askMachine}, quit)
}

// stationCommands returns what the user can do with the stations.
func (m *Model) stationCommands() []choice {
	choices := []choice{{m.keys.actions, m.openActions}}

	for _, one := range m.keys.acts {
		choices = append(choices, choice{one.Binding, func() tea.Cmd {
			step, _ := script.ParseStep(string(one.action)) // it is right

			return m.act(step)
		}})
	}

	return append(choices,
		choice{m.keys.command, m.openCommand},
		choice{m.keys.evse, m.nextEVSE},
		choice{m.keys.script, m.openScript},
		choice{m.keys.session, m.toggleSession},
		choice{m.keys.off, m.askOff},
		choice{m.keys.mark, m.toggleMark},
		choice{m.keys.markAll, m.toggleAll},
		choice{m.keys.filter, m.openFilter},
		choice{m.keys.zoom, m.toggleZoom})
}

// fleetCommands returns what the user can do with the fleet.
func (m *Model) fleetCommands() []choice {
	speed := m.fleet.GetSpeed()

	return []choice{
		{m.keys.faster, func() tea.Cmd { return m.setSpeed(speed + 1) }},
		{m.keys.slower, func() tea.Cmd { return m.setSpeed(speed - 1) }},
		{m.keys.status, func() tea.Cmd {
			m.openText("Fleet", linesOf(m.cfg.Status(m.fleet)))

			return nil
		}},
		{m.keys.stop, func() tea.Cmd {
			m.ask("Stop the fleet and all its stations?", m.stop)

			return nil
		}},
	}
}

// startKey returns the key for a new fleet. With a station on the screen, n
// cuts its network.
func (m *Model) startKey() key.Binding {
	if m.isEmpty() {
		return m.keys.start
	}

	return m.keys.fleet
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
// before any action on all stations.
func (m *Model) act(step script.Step) tea.Cmd {
	whom := m.target()
	run := func() tea.Cmd { return m.do(step, whom) }

	switch {
	case whom.name == "":
		return m.refuse("no station is selected")
	case step.Action == script.Wait, step.Action == script.WaitFor:
		return m.refuse(string(step.Action) + " works in a script only")
	case step.Action == script.Token && !m.hasToken(step, whom):
		return m.askToken(func() tea.Cmd { return m.act(step) })
	case whom.isAll, step.Action == script.Reboot:
		m.ask(step.String()+" on "+whom.name+"?", run)

		return nil
	default:
		return run()
	}
}

// refuse tells why the user cannot do something.
func (m *Model) refuse(why string) tea.Cmd {
	m.notice = notice{text: why, failed: true}

	return nil
}

// pressCommand takes a key of the field that takes any action.
func (m *Model) pressCommand(msg tea.KeyPressMsg) tea.Cmd {
	switch msg.String() {
	case escape:
		m.command.Reset()
		m.command.Blur()
		m.then = nil

		return nil
	case enter:
	default:
		return m.passOn(msg)
	}

	text := m.command.Value()
	m.command.Reset()
	m.command.Blur()

	then := m.then
	m.then = nil

	if m.refuseGone() {
		return nil
	}

	step, err := script.ParseStep(text)
	if err != nil {
		return m.refuse(reason(err))
	}

	if then != nil && step.Action == script.Token && step.Token != "" {
		m.token = step

		return then()
	}

	return m.act(step)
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
