// SPDX-License-Identifier: MIT

package station

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/evcorehq/virtual-evse/mqtt"
)

// EventName is the name of a session event, as EVerest's
// evse_manager_consumer_API names it (SessionEventEnum).
type EventName string

// Session events of everest-core 2026.10.0 (docs/upstream.md).
const (
	Authorized          EventName = "Authorized"
	Deauthorized        EventName = "Deauthorized"
	Enabled             EventName = "Enabled"
	Disabled            EventName = "Disabled"
	SessionStarted      EventName = "SessionStarted"
	AuthRequired        EventName = "AuthRequired"
	TransactionStarted  EventName = "TransactionStarted"
	PrepareCharging     EventName = "PrepareCharging"
	ChargingStarted     EventName = "ChargingStarted"
	ChargingPausedEV    EventName = "ChargingPausedEV"
	ChargingPausedEVSE  EventName = "ChargingPausedEVSE"
	StoppingCharging    EventName = "StoppingCharging"
	ChargingFinished    EventName = "ChargingFinished"
	TransactionFinished EventName = "TransactionFinished"
	SessionFinished     EventName = "SessionFinished"
	ReservationStart    EventName = "ReservationStart"
	ReservationEnd      EventName = "ReservationEnd"
	PluginTimeout       EventName = "PluginTimeout"
	SwitchingPhases     EventName = "SwitchingPhases"
	SessionResumed      EventName = "SessionResumed"
)

// Valid reports whether the name is one of the constants above.
func (n EventName) Valid() bool {
	switch n {
	case Authorized, Deauthorized, Enabled, Disabled, SessionStarted,
		AuthRequired, TransactionStarted, PrepareCharging, ChargingStarted,
		ChargingPausedEV, ChargingPausedEVSE, StoppingCharging,
		ChargingFinished, TransactionFinished, SessionFinished,
		ReservationStart, ReservationEnd, PluginTimeout, SwitchingPhases,
		SessionResumed:
		return true
	default:
		return false
	}
}

// Event is one session event of one EVSE.
type Event struct {
	// EVSE is the EVSE number, from 1.
	EVSE int
	// Name is what happened.
	Name EventName
	// SessionID is EVerest's id of the charging session.
	SessionID string
	// Time is when EVerest reported the event. It is the zero time when
	// EVerest sent no time stamp that parses as RFC 3339.
	Time time.Time
}

// sessionEventJSON is the part of evse_manager_consumer_API's
// SessionEvent that the station reads.
type sessionEventJSON struct {
	UUID      string `json:"uuid"`
	Event     string `json:"event"`
	Timestamp string `json:"timestamp"`
}

// watcher is one Events subscriber.
type watcher struct {
	// news tells that queue has an event.
	news chan struct{}

	mu    sync.Mutex // guards queue
	queue []Event
}

// Events streams the session events of every EVSE until ctx ends or the
// station stops; then the channel closes, and events that nobody has read
// are lost. Each call gets every event from the moment of the call. The
// station keeps the events for a slow reader, so end ctx when you stop
// reading.
func (s *Station) Events(ctx context.Context) (<-chan Event, error) {
	s.mu.Lock()
	running := s.bus != nil
	done := s.done
	s.mu.Unlock()

	if !running {
		return nil, ErrNotRunning
	}

	const last = 1 // more news would say the same

	sub := &watcher{
		news: make(chan struct{}, last), mu: sync.Mutex{}, queue: nil,
	}
	out := make(chan Event)

	s.watchMu.Lock()
	s.watchers[sub] = struct{}{}
	s.watchMu.Unlock()

	go func() {
		defer close(out)

		for sub.pass(ctx, done, out) {
		}

		s.watchMu.Lock()
		delete(s.watchers, sub)
		s.watchMu.Unlock()
	}()

	return out, nil
}

// add keeps an event for the reader.
func (w *watcher) add(event Event) {
	w.mu.Lock()
	w.queue = append(w.queue, event)
	w.mu.Unlock()

	select {
	case w.news <- struct{}{}:
	default: // the reader has not looked since the last one
	}
}

// take returns the events that wait, the oldest first.
func (w *watcher) take() []Event {
	w.mu.Lock()
	defer w.mu.Unlock()

	taken := w.queue
	w.queue = nil

	return taken
}

// pass waits for events and passes them to the reader. It reports whether to
// go on, which ends with ctx or done. After a reboot, the new forward can
// still add its events to a watcher of the old one. Those are not passed on,
// because done is closed by then.
func (w *watcher) pass(
	ctx context.Context, done <-chan struct{}, out chan<- Event,
) bool {
	select {
	case <-w.news:
	case <-ctx.Done():
		return false
	case <-done:
		return false
	}

	for _, event := range w.take() {
		select {
		case <-done:
			return false
		default:
		}

		select {
		case out <- event:
		case <-ctx.Done():
			return false
		case <-done:
			return false
		}
	}

	return true
}

// forward passes session events to the watchers until ctx ends or the
// broker connection closes. It drains the heartbeats, which the client
// would otherwise hold up. On return it closes done, which ends every
// watcher.
func (s *Station) forward(
	ctx context.Context,
	beats, events <-chan mqtt.Message,
	done chan<- struct{},
) {
	defer close(done)

	for s.forwardOne(ctx, beats, events) {
	}
}

// forwardOne handles one message and reports whether to go on.
func (s *Station) forwardOne(
	ctx context.Context,
	beats, events <-chan mqtt.Message,
) bool {
	select {
	case <-ctx.Done():
		return false
	case _, open := <-beats:
		return open
	case msg, open := <-events:
		if !open {
			return false
		}

		event, ok := parseEvent(msg)
		if ok {
			s.send(event)
		}

		return true
	}
}

// send passes an event to every watcher. It does not wait for the readers.
func (s *Station) send(event Event) {
	s.watchMu.Lock()
	defer s.watchMu.Unlock()

	for sub := range s.watchers {
		sub.add(event)
	}
}

// parseEvent reads a session event. The EVSE comes from the module id in
// the topic (evse_api_N), since EVerest's connector_id may be absent.
func parseEvent(msg mqtt.Message) (Event, bool) {
	var event Event

	evse, ok := evseOfTopic(msg.Topic)
	if !ok {
		return event, false
	}

	var raw sessionEventJSON

	err := json.Unmarshal(msg.Payload, &raw)
	if err != nil || raw.Event == "" {
		return event, false
	}

	stamp, err := time.Parse(time.RFC3339Nano, raw.Timestamp)
	if err != nil {
		stamp = time.Time{}
	}

	return Event{
		EVSE:      evse,
		Name:      EventName(raw.Event),
		SessionID: raw.UUID,
		Time:      stamp,
	}, true
}

// moduleLevel is the index of the module id in an API topic:
// everest_api/1/<api>/<module>/<dir>/<name>.
const moduleLevel = 3

// noEVSE is the EVSE number of a topic that names none.
const noEVSE = 0

func evseOfTopic(topic string) (int, bool) {
	levels := strings.Split(topic, "/")
	if len(levels) <= moduleLevel {
		return noEVSE, false
	}

	number, found := strings.CutPrefix(levels[moduleLevel], evseModulePfx)
	if !found {
		return noEVSE, false
	}

	evse, err := strconv.Atoi(number)
	if err != nil || evse < firstEVSE {
		return noEVSE, false
	}

	return evse, true
}
