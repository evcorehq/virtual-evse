// SPDX-License-Identifier: MIT

package tui

import (
	"context"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/evcorehq/virtual-evse/internal/ocpplog"
	"github.com/evcorehq/virtual-evse/station"
	"github.com/evcorehq/virtual-evse/vevseapi"
)

const (
	// maxMessages is the number of messages that the screen keeps.
	maxMessages = 2000
	// maxBatch is the number of messages that one update takes at most, so
	// the screen stays alive while a long history arrives.
	maxBatch = 256
)

// traffic follows the OCPP messages of one station.
type traffic struct {
	stationID string
	stop      context.CancelFunc
	arrived   chan message
	// names is used only by the goroutine that reads the stream.
	names    *ocpplog.Names
	messages []message
	// ended tells that the stream ended, for example because the station
	// is not up yet.
	ended bool
	// above is the number of newer messages below the screen.
	above int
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

// follow opens the messages of a station, and closes those of the station
// before it.
func (m *Model) follow(stationID string) tea.Cmd {
	m.unfollow()

	ctx, cancel := context.WithCancel(m.ctx)
	opened := &traffic{
		stationID: stationID, stop: cancel,
		arrived: make(chan message, maxBatch), names: ocpplog.NewNames(),
		messages: nil, ended: false, above: none,
	}
	m.traffic = opened

	return func() tea.Msg {
		go opened.read(ctx, m.cfg.Stations)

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

	msg.from.add(msg.messages)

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

// add appends messages. A user who reads older ones keeps their place.
func (t *traffic) add(batch []message) {
	t.messages = append(t.messages, batch...)
	if surplus := len(t.messages) - maxMessages; surplus > none {
		t.messages = slices.Delete(t.messages, none, surplus)
	}

	if t.above > none {
		t.scroll(len(batch))
	}
}

// scroll moves the view by lines, up when lines is above 0.
func (t *traffic) scroll(lines int) {
	t.above = min(max(none, t.above+lines), max(none, len(t.messages)-1))
}

// draw returns the panel with the messages.
func (t *traffic) draw(colors *theme, width, height int) string {
	last := len(t.messages) - t.above
	first := max(none, last-(height-frameHeight))
	lines := make([]string, none, height)

	for _, each := range t.messages[first:last] {
		lines = append(lines, each.line(colors))
	}

	note := "live"

	switch {
	case t.above > none:
		note = fmt.Sprintf("%d newer below", t.above)
	case t.ended:
		note = "no connection to the station"
	default:
	}

	return panel{
		title: "OCPP messages", note: note, border: colors.line,
		lines: lines,
	}.render(colors, width, height)
}

// line returns a message as "time > Action content".
func (m message) line(colors *theme) string {
	arrow := paint(colors.good, "<")
	if m.GetSent() {
		arrow = paint(colors.busy, ">")
	}

	return colors.faint.Render(clock(m.GetTime())) + space + arrow + space +
		colors.strong.Render(clean(m.Action)) + space +
		colors.plain.Render(clean(m.Content))
}
