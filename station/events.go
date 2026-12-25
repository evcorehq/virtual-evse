// SPDX-License-Identifier: MIT

package station

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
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
	ctx context.Context //nolint:containedctx // ends this subscription
	out chan Event
}

// Events streams the session events of every EVSE until ctx ends or the
// station stops; then the channel closes. Each call gets every event from
// the moment of the call. Read the channel promptly: the station waits
// for a slow reader before it passes on the next event.
func (s *Station) Events(ctx context.Context) (<-chan Event, error) {
	s.mu.Lock()
	running := s.bus != nil
	done := s.done
	s.mu.Unlock()

	if !running {
		return nil, ErrNotRunning
	}

	sub := &watcher{ctx: ctx, out: make(chan Event)}

	s.watchMu.Lock()
	s.watchers[sub] = struct{}{}
	s.watchMu.Unlock()

	go func() {
		select {
		case <-ctx.Done():
			s.unwatch(sub)
		case <-done: // forward closed every watcher
		}
	}()

	return sub.out, nil
}

// unwatch removes and closes one watcher, if it is still registered.
func (s *Station) unwatch(sub *watcher) {
	s.watchMu.Lock()
	defer s.watchMu.Unlock()

	_, ok := s.watchers[sub]
	if ok {
		delete(s.watchers, sub)
		close(sub.out)
	}
}

// forward passes session events to the watchers until ctx ends or the
// broker connection closes. It drains the heartbeats, which the client
// would otherwise hold up. On return it closes every watcher, then done.
func (s *Station) forward(
	ctx context.Context,
	beats, events <-chan mqtt.Message,
	done chan<- struct{},
) {
	defer close(done)
	defer s.closeWatchers()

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
			s.send(ctx, event)
		}

		return true
	}
}

func (s *Station) send(ctx context.Context, event Event) {
	s.watchMu.Lock()
	defer s.watchMu.Unlock()

	for sub := range s.watchers {
		select {
		case sub.out <- event:
		case <-sub.ctx.Done():
		case <-ctx.Done():
			return
		}
	}
}

func (s *Station) closeWatchers() {
	s.watchMu.Lock()
	defer s.watchMu.Unlock()

	for sub := range s.watchers {
		delete(s.watchers, sub)
		close(sub.out)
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
