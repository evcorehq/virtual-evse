// SPDX-License-Identifier: MIT

// Package testutil holds the hand-written fakes that the server and CLI
// tests use in place of EVerest (docs/testing.md section 1): a Runtime that
// records its calls and a Bus that answers like the EVerest API modules.
package testutil

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/evcorehq/virtual-evse/backend"
	"github.com/evcorehq/virtual-evse/mqtt"
	"github.com/evcorehq/virtual-evse/render"
	"github.com/evcorehq/virtual-evse/server"
	"github.com/evcorehq/virtual-evse/station"
)

const (
	heartbeatFilter = "everest_api/1/+/+/e2m/heartbeat"
	// EventsFilter is the filter the station subscribes to for events.
	EventsFilter = "everest_api/1/evse_manager_consumer/+/e2m/session_event"
	evseModule   = "evse_api_"
	firstEVSE    = 1
	dirMode      = 0o700
	fileMode     = 0o600
	wrapTestutil = "testutil: %w"
	extraBuffer  = 1
	pollEvery    = 10 * time.Millisecond
)

// Runtime records Start and Stop and does nothing else.
type Runtime struct {
	mu      sync.Mutex
	started []string
	stopped []string
}

// Start records the station name.
func (r *Runtime) Start(_ context.Context, st backend.Station) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.started = append(r.started, st.Name)

	return nil
}

// Stop records the station name.
func (r *Runtime) Stop(_ context.Context, name string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.stopped = append(r.stopped, name)

	return nil
}

// Stopped returns the names Stop was called with.
func (r *Runtime) Stopped() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]string(nil), r.stopped...)
}

// runs reports whether the station with this name was started.
func (r *Runtime) runs(name string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Contains(r.started, name)
}

// Bus answers a new heartbeat subscription with the heartbeats of
// token_api and of evse_api_1 to evse_api_N, and a new event subscription
// with Enabled for every EVSE. It records what the station publishes.
type Bus struct {
	evses int

	mu        sync.Mutex
	subs      map[string]chan mqtt.Message
	published []mqtt.Message
	closed    bool
}

// NewBus returns a bus for a station with evses EVSEs.
func NewBus(evses int) *Bus {
	return &Bus{
		evses:     evses,
		mu:        sync.Mutex{},
		subs:      map[string]chan mqtt.Message{},
		published: nil,
		closed:    false,
	}
}

// Publish records the message.
func (b *Bus) Publish(topic string, payload []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.published = append(b.published,
		mqtt.Message{Topic: topic, Payload: payload})

	return nil
}

// Subscribe returns a channel that already holds EVerest's answer.
func (b *Bus) Subscribe(
	_ context.Context,
	filter string,
) (<-chan mqtt.Message, error) {
	out := make(chan mqtt.Message, b.evses+b.evses+extraBuffer)

	for evse := firstEVSE; evse <= b.evses; evse++ {
		module := evseModule + strconv.Itoa(evse)

		switch filter {
		case heartbeatFilter:
			out <- heartbeat(mqtt.EvseManagerConsumerAPI, module)
		case EventsFilter:
			out <- Event(evse, station.Enabled, "")
		default:
		}
	}

	if filter == heartbeatFilter {
		out <- heartbeat(mqtt.AuthTokenProviderAPI, "token_api")
	}

	b.mu.Lock()
	b.subs[filter] = out
	b.closed = false // a rebooted station uses the bus again
	b.mu.Unlock()

	return out, nil
}

// Close closes every subscription once.
func (b *Bus) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if !b.closed {
		b.closed = true

		for _, out := range b.subs {
			close(out)
		}
	}

	return nil
}

// Push sends a message on the subscription of filter.
func (b *Bus) Push(filter string, msg mqtt.Message) {
	b.mu.Lock()
	out := b.subs[filter]
	b.mu.Unlock()

	out <- msg
}

// Published returns the topics the station published, in order.
func (b *Bus) Published() []string {
	b.mu.Lock()
	defer b.mu.Unlock()

	topics := make([]string, len(b.published))
	for index, msg := range b.published {
		topics[index] = msg.Topic
	}

	return topics
}

// Event returns a session event message of an EVSE.
func Event(evse int, name station.EventName, sessionID string) mqtt.Message {
	return mqtt.Message{
		Topic: mqtt.APITopic(mqtt.EvseManagerConsumerAPI,
			evseModule+strconv.Itoa(evse), mqtt.EverestToModule,
			"session_event"),
		Payload: []byte(`{"uuid":"` + sessionID + `","event":"` +
			string(name) + `","timestamp":"2026-12-21T12:00:00Z"}`),
	}
}

func heartbeat(api, module string) mqtt.Message {
	return mqtt.Message{
		Topic:   mqtt.APITopic(api, module, mqtt.EverestToModule, "heartbeat"),
		Payload: []byte("1"),
	}
}

// everestRoot is the folder of the stations as the fake EVerest sees it.
const everestRoot = "/var/lib/vevse"

// Stations builds stations on fakes, in folders under dir, and keeps the
// bus of each one by station identity.
type Stations struct {
	Dir     string
	Runtime *Runtime

	mu    sync.Mutex
	buses map[string]*Bus
}

// NewStations returns a station factory for the folder dir.
func NewStations(dir string) *Stations {
	return &Stations{
		Dir:     dir,
		Runtime: &Runtime{mu: sync.Mutex{}, started: nil, stopped: nil},
		mu:      sync.Mutex{},
		buses:   map[string]*Bus{},
	}
}

// New builds a station on a new fake bus; it has the shape of
// server.NewStationFunc.
//
//nolint:ireturn // server.NewStationFunc returns the interface
func (f *Stations) New(setup server.Setup) (server.Station, error) {
	prof := setup.Profile
	bus := NewBus(prof.EVSEs)

	f.mu.Lock()
	f.buses[prof.StationID] = bus
	f.mu.Unlock()

	vevse, err := station.New(station.Config{
		Profile: prof,
		Dir:     filepath.Join(f.Dir, prof.StationID),
		// EVerest runs on Linux and sees a slash path, also when the
		// tests run on Windows.
		EVerestDir: path.Join(everestRoot, prof.StationID),
		Runtime:    f.Runtime,
		Dial: func(context.Context) (station.Bus, error) {
			return bus, nil
		},
		Demand: setup.Demand,
		Relay:  setup.Relay,
	})
	if err != nil {
		return nil, fmt.Errorf(wrapTestutil, err)
	}

	return vevse, nil
}

// LogMessage adds a message to the OCPP log of a station, as EVerest writes
// it. file names the log, such as "boot1".
func (f *Stations) LogMessage(stationID, file, header, text string) error {
	dir := filepath.Join(f.Dir, stationID, render.OCPPLogDir)

	err := os.MkdirAll(dir, dirMode)
	if err != nil {
		return fmt.Errorf(wrapTestutil, err)
	}

	//nolint:gosec // a file in the test's folder
	log, err := os.OpenFile(filepath.Join(dir, file+".log"),
		os.O_APPEND|os.O_CREATE|os.O_WRONLY, fileMode)
	if err != nil {
		return fmt.Errorf(wrapTestutil, err)
	}

	_, err = fmt.Fprintf(log, "%s\n%s\n\n", header, text)
	if err != nil {
		return fmt.Errorf(wrapTestutil, err)
	}

	err = log.Close()
	if err != nil {
		return fmt.Errorf(wrapTestutil, err)
	}

	return nil
}

// Boot waits until a station starts, and logs its BootNotification, which
// the CSMS accepts.
func (f *Stations) Boot(ctx context.Context, stationID string) error {
	for !f.Runtime.runs("vevse-" + stationID) {
		select {
		case <-ctx.Done():
			return fmt.Errorf(wrapTestutil, ctx.Err())
		case <-time.After(pollEvery):
		}
	}

	return f.exchange(stationID, "BootNotification",
		`{"chargePointModel":"m","chargePointVendor":"v"}`,
		`{"currentTime":"2026-12-25T00:00:00Z","interval":300,`+
			`"status":"Accepted"}`)
}

// Transaction logs an accepted StartTransaction and an answered
// StopTransaction.
func (f *Stations) Transaction(stationID string) error {
	err := f.exchange(stationID, "StartTransaction",
		`{"connectorId":1,"idTag":"EC000001","meterStart":0,`+
			`"timestamp":"2026-12-25T00:00:00Z"}`,
		`{"idTagInfo":{"status":"Accepted"},"transactionId":7}`)
	if err != nil {
		return err
	}

	return f.exchange(stationID, "StopTransaction",
		`{"meterStop":10,"timestamp":"2026-12-25T00:10:00Z",`+
			`"transactionId":7}`, `{}`)
}

// Bus returns the bus of a station.
func (f *Stations) Bus(stationID string) *Bus {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.buses[stationID]
}

// exchange adds a request of a station and the answer of its CSMS to the
// OCPP log.
func (f *Stations) exchange(stationID, action, request, answer string) error {
	const boot = "boot1"

	err := f.LogMessage(stationID, boot,
		"2026-12-25T12:00:00.000Z: ChargePoint>CentralSystem "+action,
		fmt.Sprintf(`[2,"%s-1","%s",%s]`, action, action, request))
	if err != nil {
		return err
	}

	return f.LogMessage(stationID, boot,
		"2026-12-25T12:00:00.250Z: CentralSystem>ChargePoint "+action,
		fmt.Sprintf(`[3,"%s-1",%s]`, action, answer))
}
