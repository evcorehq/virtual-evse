// SPDX-License-Identifier: MIT

package tui

import (
	"context"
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
	asked  bool
	lost   string
	notice notice

	// selected is the identity of the station with the cursor.
	selected string
	marked   map[string]bool
	// stations is the table of the fleet screen.
	stations table.Model
	help     help.Model
	// spinner turns while a station starts.
	spinner   spinner.Model
	isTurning bool

	// traffic is not nil on the screen of one station.
	traffic *traffic
	// form, question and command take the keys while they are open.
	form     *form
	question *question
	command  textinput.Model
	helping  bool
}

// question asks the user before a call that is hard to undo.
type question struct {
	text string
	yes  func() tea.Cmd
}

// NewModel returns a model that calls the server until ctx ends.
func NewModel(ctx context.Context, cfg Config) *Model {
	command := textinput.New()
	command.Prompt = ": "
	command.Placeholder = "demand 10 1"
	command.ShowSuggestions = true
	keys, colors := newKeyMap(), newTheme(true)
	command.SetSuggestions(keys.commands())

	return &Model{
		ctx: ctx, cfg: cfg,
		width: none, height: none, colors: colors,
		keys: keys, fleet: nil, asked: false, lost: "",
		notice: notice{text: "", failed: false}, selected: "",
		marked:   map[string]bool{},
		stations: newGrid(&colors, &keys), help: newHelp(&colors),
		spinner:   spinner.New(spinner.WithSpinner(spinner.MiniDot)),
		isTurning: false, traffic: nil, form: nil, question: nil,
		command: command, helping: false,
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

	return m, cmd
}

// layOut gives the tables and the views their size and content.
func (m *Model) layOut() {
	if m.width < minWidth || m.height < minHeight || m.fleet == nil {
		return
	}

	m.fillStations()

	if m.traffic != nil {
		m.traffic.resize(m.width, m.height-barsHeight-stationHeight)
	}
}

func (m *Model) take(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tickMsg:
		return tea.Batch(tick(), m.look(), m.retry())
	case fleetMsg:
		m.setFleet(msg)

		return m.turnSpinner()
	case spinner.TickMsg:
		return m.moveSpinner(msg)
	case doneMsg:
		m.setNotice(msg)

		return m.look()
	case trafficMsg:
		return m.receive(msg)
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.BackgroundColorMsg:
		m.setTheme(newTheme(msg.IsDark()))
	case tea.KeyPressMsg:
		return m.press(msg)
	default:
		return m.passOn(msg)
	}

	return nil
}

// setTheme changes the colors.
func (m *Model) setTheme(colors theme) {
	m.colors = colors
	m.stations = newGrid(&m.colors, &m.keys)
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

	var cmd tea.Cmd

	m.command, cmd = m.command.Update(msg)

	return cmd
}

// retry opens the messages of a station again when it was not up yet.
func (m *Model) retry() tea.Cmd {
	if m.traffic == nil || !m.traffic.ended ||
		len(m.traffic.messages) > none {
		return nil
	}

	return m.follow(m.traffic.stationID)
}

// setFleet takes the state of the fleet.
func (m *Model) setFleet(msg fleetMsg) {
	if msg.err != nil && !isNoFleet(msg.err) {
		m.lost = reason(msg.err)

		return
	}

	m.asked, m.lost, m.fleet = true, "", msg.fleet

	if m.place() >= none {
		return
	}

	// The fleet stopped, or it is another one.
	m.unfollow()
	clear(m.marked)

	m.selected = ""
	if len(m.fleet.GetStations()) > none {
		m.selected = m.fleet.GetStations()[none].GetStationId()
	}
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

// place returns the place of the selected station, or -1.
func (m *Model) place() int {
	return slices.IndexFunc(m.fleet.GetStations(),
		func(one *vevseapi.FleetStation) bool {
			return one.GetStationId() == m.selected
		})
}

// press takes a key. An open window takes it first.
func (m *Model) press(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case msg.String() == interrupt:
		return tea.Quit
	case m.helping:
		m.helping = false

		return nil
	case m.question != nil:
		return m.answer(msg)
	case m.form != nil:
		return m.pressForm(msg)
	case m.command.Focused():
		return m.pressCommand(msg)
	default:
		return m.pressAny(msg)
	}
}

// answer takes the answer to the question: any key but yes means no.
func (m *Model) answer(msg tea.KeyPressMsg) tea.Cmd {
	asked := m.question
	m.question = nil

	if !key.Matches(msg, m.keys.yes) {
		return nil
	}

	return asked.yes()
}

// pressAny takes a key that works on both screens.
func (m *Model) pressAny(msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case key.Matches(msg, m.keys.quit):
		return tea.Quit
	case key.Matches(msg, m.keys.help):
		m.helping = true

		return nil
	case m.fleet == nil:
		return m.pressEmpty(msg)
	case key.Matches(msg, m.keys.stop):
		m.question = &question{
			text: "Stop the fleet and all its stations?", yes: m.stop,
		}

		return nil
	case key.Matches(msg, m.keys.command):
		return m.command.Focus()
	}

	return tea.Batch(m.pressSpeed(msg), m.pressAct(msg), m.pressScreen(msg))
}

// pressEmpty takes a key while no fleet runs.
func (m *Model) pressEmpty(msg tea.KeyPressMsg) tea.Cmd {
	if !m.asked || !key.Matches(msg, m.keys.start) {
		return nil
	}

	m.form = newForm(m.cfg.Fields, &m.colors)

	return m.form.Init()
}

// pressSpeed changes the speed by one.
func (m *Model) pressSpeed(msg tea.KeyPressMsg) tea.Cmd {
	speed := m.fleet.GetSpeed()

	switch {
	case key.Matches(msg, m.keys.faster):
		speed++
	case key.Matches(msg, m.keys.slower):
		speed--
	default:
		return nil
	}

	return m.setSpeed(speed)
}

// pressAct does the action of a key.
func (m *Model) pressAct(msg tea.KeyPressMsg) tea.Cmd {
	for _, one := range m.keys.acts {
		if key.Matches(msg, one.Binding) {
			return m.ask(string(one.action))
		}
	}

	return nil
}

// ask does an action on the target. It asks first before a reboot, and
// before any action on the whole fleet.
func (m *Model) ask(action string) tea.Cmd {
	whom, stationIDs := m.target()
	run := func() tea.Cmd { return m.do(action, whom, stationIDs) }

	if len(stationIDs) > none && action != string(script.Reboot) {
		return run()
	}

	m.question = &question{text: action + " on " + whom + "?", yes: run}

	return nil
}

// target returns the stations that an action is for: the open one, the
// marked ones, or the one with the cursor. No identity means all of them.
func (m *Model) target() (string, []string) {
	count := len(m.marked)

	switch {
	case m.traffic != nil, count == none:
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

	return m.ask(step.String())
}

// pressScreen takes a key of the screen.
func (m *Model) pressScreen(msg tea.KeyPressMsg) tea.Cmd {
	if m.traffic != nil {
		return m.pressStation(msg)
	}

	return m.pressFleet(msg)
}
