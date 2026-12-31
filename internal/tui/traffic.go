// SPDX-License-Identifier: MIT

package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"github.com/evcorehq/virtual-evse/internal/ocpplog"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/station"
	"github.com/evcorehq/virtual-evse/vevseapi"
)

const (
	// maxMessages is the number of messages that the screen keeps.
	maxMessages = 2000
	// maxBatch is the number of messages that one update takes at most, so
	// the screen stays alive while a long history arrives.
	maxBatch = 256
	noPlace  = -1
)

// traffic follows the OCPP messages of one station, or its session events.
type traffic struct {
	stationID string
	// isSession is true for the session events. Their stream has no history.
	isSession bool
	stop      context.CancelFunc
	arrived   chan message
	// names is used only by the goroutine that reads the stream.
	names    *ocpplog.Names
	messages []message
	// lines are the messages as the view shows them.
	lines []string
	view  viewport.Model
	// ended tells that the stream ended, for example because the station
	// is not up yet.
	ended bool
	// isOld tells that the messages are those of the stream before.
	isOld bool
	// start is the time and the text of the first message of the stream. A
	// station that started again has a new history, so it differs there.
	start string
	// dropped is the number of old messages that the screen let go.
	dropped int
	// place is the line that the user reads, counted from the start of the
	// stream, while the new stream has not brought it again. Otherwise it
	// is noPlace.
	place int
}

// message is an OCPP message with its action.
type message struct {
	*vevseapi.WatchMessagesResponse
	ocpplog.Named
}

// trafficMsg brings new messages of a stream. None means that it ended.
type trafficMsg struct {
	from     *traffic
	messages []message
}

// watchMsg asks for the messages of a station.
type watchMsg string

// watch opens the messages of the selected station. It waits a moment, so a
// cursor that runs over many stations does not open them all.
func (m *Model) watch() tea.Cmd {
	const moment = 150 * time.Millisecond

	wanted := m.selected
	if m.isEmpty() || m.side == fleetPane {
		wanted = ""
	}

	if wanted == m.watched {
		return nil
	}

	m.unfollow()

	m.watched = wanted
	if wanted == "" {
		return nil
	}

	return tea.Tick(moment, func(time.Time) tea.Msg {
		return watchMsg(wanted)
	})
}

// openWatched opens the messages, unless the cursor moved on.
func (m *Model) openWatched(msg watchMsg) tea.Cmd {
	if string(msg) != m.watched || m.traffic != nil {
		return nil
	}

	return m.follow(m.watched)
}

// follow opens the messages of a station, and closes those of the station
// before it.
func (m *Model) follow(stationID string) tea.Cmd {
	m.unfollow()

	version := profile.OCPP16 // of a server that does not tell the version

	for _, one := range m.all() {
		if one.GetStationId() == stationID && one.GetOcppVersion() != "" {
			version = profile.Version(one.GetOcppVersion())
		}
	}

	ctx, cancel := context.WithCancel(m.ctx)
	opened := &traffic{
		stationID: stationID, isSession: m.showsSession, stop: cancel,
		arrived:  make(chan message, maxBatch),
		names:    ocpplog.NewNames(version),
		messages: nil, lines: nil, view: viewport.New(), ended: false,
		isOld: false, start: "", dropped: none, place: noPlace,
	}
	opened.view.KeyMap = m.keys.view()
	m.traffic = opened

	read := opened.read
	if opened.isSession {
		read = opened.readSession
	}

	return func() tea.Msg {
		go read(ctx, m.cfg.Stations)

		return opened.next()
	}
}

// unfollow closes the stream of messages.
func (m *Model) unfollow() {
	if m.traffic != nil {
		m.traffic.stop()
		m.traffic = nil
	}
}

// receive adds messages. Those of a stream that was closed are dropped.
func (m *Model) receive(msg trafficMsg) tea.Cmd {
	if msg.from != m.traffic {
		return nil
	}

	if len(msg.messages) == none {
		msg.from.ended = true

		return nil
	}

	msg.from.add(&m.colors, msg.messages)

	return msg.from.next
}

// read passes the messages of the station on until the stream ends.
func (t *traffic) read(
	ctx context.Context,
	client vevseapi.StationServiceClient,
) {
	defer close(t.arrived)

	stream, err := client.WatchMessages(ctx,
		&vevseapi.WatchMessagesRequest{StationId: t.stationID})
	if err != nil {
		return
	}

	for {
		next, err := stream.Recv()
		if err != nil {
			return
		}

		// A message that is not OCPP-J is shown as it is.
		named, _ := t.names.Next(station.Message{
			Time: next.GetTime().AsTime(), Sent: next.GetSent(),
			Text: next.GetText(),
		})

		select {
		case t.arrived <- message{
			WatchMessagesResponse: next, Named: named,
		}:
		case <-ctx.Done():
			return
		}
	}
}

// readSession passes the session events of the station on until the stream
// ends.
func (t *traffic) readSession(
	ctx context.Context,
	client vevseapi.StationServiceClient,
) {
	defer close(t.arrived)

	stream, err := client.WatchEvents(ctx,
		&vevseapi.WatchEventsRequest{StationId: t.stationID})
	if err != nil {
		return
	}

	for {
		next, err := stream.Recv()
		if err != nil {
			return
		}

		select {
		case t.arrived <- message{
			WatchMessagesResponse: &vevseapi.WatchMessagesResponse{
				Time: next.GetTime(), Sent: false, Text: "",
			},
			Named: ocpplog.Named{
				Action: next.GetName(), Content: fmt.Sprintf(
					"on EVSE %d, session %s", next.GetEvse(),
					next.GetSessionId()),
				IsAnswer: false,
			},
		}:
		case <-ctx.Done():
			return
		}
	}
}

// next waits for the next message, and takes those that are already there
// with it.
//
//nolint:ireturn // tea.Cmd asks for this signature
func (t *traffic) next() tea.Msg {
	var batch []message

	for next := range t.arrived {
		batch = append(batch, next)
		if len(t.arrived) == none || len(batch) == maxBatch {
			break
		}
	}

	return trafficMsg{from: t, messages: batch}
}

// keep shows the messages of the stream before, until the first one of this
// stream comes: a stream starts with all messages of the station. Session
// events do not come again, so they stay.
func (t *traffic) keep(before *traffic) {
	t.messages, t.lines, t.view = before.messages, before.lines, before.view
	t.isOld, t.start = !t.isSession, before.start
	t.dropped, t.place = before.dropped, before.place
}

// forget drops the messages of the stream before. A user who reads older
// ones gets their place back once the new stream has brought it.
func (t *traffic) forget() {
	if t.place == noPlace && !t.view.AtBottom() {
		t.place = t.dropped + t.view.YOffset()
	}

	t.messages, t.lines, t.isOld, t.dropped = nil, nil, false, none
}

// add appends messages. A user who reads older ones keeps their place.
func (t *traffic) add(colors *theme, batch []message) {
	if t.isOld {
		t.forget()
	}

	first := batch[none]
	start := first.GetTime().AsTime().String() + first.GetText()

	if len(t.messages) == none && start != t.start {
		t.start, t.place = start, noPlace // the line is not in this history
		t.view.GotoBottom()
	}

	isLive, place := t.view.AtBottom(), t.dropped+t.view.YOffset()
	if t.place != noPlace {
		isLive, place = false, t.place
	}

	t.messages = append(t.messages, batch...)
	for _, each := range batch {
		t.lines = append(t.lines, each.line(colors))
	}

	surplus := max(none, len(t.messages)-maxMessages)
	t.messages = slices.Delete(t.messages, none, surplus)
	t.lines = slices.Delete(t.lines, none, surplus)
	t.dropped += surplus
	t.view.SetContentLines(t.lines)

	if isLive {
		t.view.GotoBottom()

		return
	}

	t.moveTo(place)
}

// moveTo shows a line, counted from the start of the stream. When there are
// not that many yet, the view stays at the bottom, and the next messages
// bring it closer.
func (t *traffic) moveTo(place int) {
	t.view.SetYOffset(max(none, place-t.dropped))

	t.place = noPlace
	if t.view.AtBottom() {
		t.place = place
	}
}

// paint draws the messages again, in other colors.
func (t *traffic) paint(colors *theme) {
	for index, each := range t.messages {
		t.lines[index] = each.line(colors)
	}

	t.view.SetContentLines(t.lines)
}

// resize gives the view its size.
func (t *traffic) resize(width, height int) {
	isLive, place := t.view.AtBottom(), t.dropped+t.view.YOffset()
	if t.place != noPlace {
		isLive, place = false, t.place
	}

	t.view.SetWidth(width)
	t.view.SetHeight(height)

	if isLive {
		t.view.GotoBottom()

		return
	}

	t.moveTo(place)
}

// scroll takes a key that moves the view.
func (t *traffic) scroll(msg tea.KeyPressMsg, keys *keyMap) {
	before := t.view.YOffset()

	switch {
	case key.Matches(msg, keys.first):
		t.view.GotoTop()

		if t.place != noPlace {
			t.place = none // the start of the stream
		}
	case key.Matches(msg, keys.last):
		t.view.GotoBottom()

		t.place = noPlace
	default:
		t.view, _ = t.view.Update(msg) // it has no commands
	}

	// Any other key leaves the place that the new stream still has to bring.
	if t.view.YOffset() != before {
		t.place = noPlace
	}
}

// wheel moves the view, down when lines is above 0.
func (t *traffic) wheel(lines int) {
	t.place = noPlace
	t.view.SetYOffset(t.view.YOffset() + lines)
}

// panel returns the panel with the messages.
func (t *traffic) panel(colors *theme) panel {
	note := "live"

	switch {
	case !t.view.AtBottom():
		note = fmt.Sprintf("%d newer below",
			len(t.lines)-t.view.YOffset()-t.view.Height())
	case t.ended:
		note = "no connection to the station"
	case t.isOld:
		note = "connecting to the station"
	case t.place != noPlace:
		note = "paused" // the next messages come below
	default:
	}

	return panel{
		title: trafficTitle[t.isSession], note: note, border: colors.line,
		lines: strings.Split(t.view.View(), "\n"),
	}
}

//nolint:gochecknoglobals // a constant table, by whether it shows a session
var trafficTitle = map[bool]string{
	true: "[0] Session events", false: "[0] OCPP messages",
}

// line returns a message as "time > Action content".
// A session event has no text, and no arrow.
func (m message) line(colors *theme) string {
	arrow := paint(colors.good, "<")

	switch {
	case m.GetSent():
		arrow = paint(colors.busy, ">")
	case m.GetText() == "":
		arrow = paint(colors.good, "·")
	default:
	}

	return colors.faint.Render(clock(m.GetTime())) + space + arrow + space +
		colors.strong.Render(clean(m.Action)) + space +
		colors.plain.Render(clean(m.Content))
}
