// SPDX-License-Identifier: MIT

package station

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/evcorehq/virtual-evse/backend"
	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/internal/ocppfile"
	"github.com/evcorehq/virtual-evse/internal/relay"
	"github.com/evcorehq/virtual-evse/mqtt"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/render"
)

// Errors of the station API. They are wrapped, so test them with
// errors.Is.
var (
	// ErrInvalidConfig means a [Config] field is missing or wrong.
	ErrInvalidConfig = errors.New("station: invalid config")
	// ErrNoEVSE means the EVSE number is not 1 to the profile's EVSEs.
	ErrNoEVSE = errors.New("station: no such EVSE")
	// ErrNotRunning means the station is not started, or is stopped.
	ErrNotRunning = errors.New("station: not running")
	// ErrRunning means Start was called on a running station.
	ErrRunning = errors.New("station: already running")
	// ErrNotReady means EVerest did not report ready before the context
	// of Start ended.
	ErrNotReady = errors.New("station: EVerest not ready")
	// ErrNoRelay means the network of a station without [Config] Relay
	// cannot be cut.
	ErrNoRelay = errors.New("station: started without the relay")
	// ErrDCDemand means the station is a DC charger, where the car always asks
	// for all the power.
	ErrDCDemand = errors.New("station: a DC charger has a fixed demand")
)

// Module ids and topic names of the rendered manager configuration
// (render package) and of the EVerest API.
const (
	tokenModule   = "token_api"
	evseModulePfx = "evse_api_"
	heartbeat     = "heartbeat"
	sessionEvent  = "session_event"
	providedToken = "provided_token"
	anyLevel      = "+"
	clientPrefix  = "vevse-"
	firstEVSE     = 1
	fileMode      = 0o600
	dirMode       = 0o700
)

// noneLeft is the length of an empty set.
const noneLeft = 0

// Error formats.
const (
	wrapStation = "station: %w"
	wrapTwo     = "%w: %w"
)

// dialRetry is the pause between two attempts to reach the broker while
// EVerest starts.
const dialRetry = 500 * time.Millisecond

// stopWait bounds the clean-up after a failed start.
const stopWait = 30 * time.Second

// Bus publishes and subscribes on the EVerest broker. [mqtt.Client]
// implements it; tests use a fake.
type Bus interface {
	Publish(topic string, payload []byte) error
	Subscribe(ctx context.Context, filter string) (<-chan mqtt.Message, error)
	Close() error
}

// DialFunc connects to the station's broker.
type DialFunc func(ctx context.Context) (Bus, error)

// DialBroker returns a [DialFunc] for the MQTT broker at address
// (host:port), with clientID as the MQTT client id.
func DialBroker(address, clientID string) DialFunc {
	return func(ctx context.Context) (Bus, error) {
		return mqtt.Dial(ctx, address, clientID)
	}
}

// Config is what a station needs.
type Config struct {
	// Profile is the station profile. It must be valid.
	Profile profile.Profile
	// Dir is the absolute station folder on this host. Start creates it
	// and writes the rendered files there; EVerest keeps the station's
	// databases in it.
	Dir string
	// EVerestDir is the station folder as EVerest sees it: an absolute
	// slash path, since EVerest runs on Linux. Empty means Dir, which is
	// right when EVerest runs on this host (backend.Process).
	EVerestDir string
	// Runtime starts and stops EVerest, for example a *backend.Process.
	Runtime backend.Runtime
	// Dial connects to the station's MQTT broker. [DialBroker] returns
	// one for a broker address.
	Dial DialFunc
	// Demand is the power a newly plugged-in car draws.
	Demand carsim.Demand
	// Relay puts a relay between the station and the CSMS, so that
	// [Station.NetworkDown] can cut the connection. It works with every
	// security profile, and the OCPP settings of the station do not change:
	// EVerest finds the relay in its environment. It needs EVerest on this
	// host.
	Relay bool
}

func (c Config) validate() error {
	err := c.Profile.Validate()
	if err != nil {
		return fmt.Errorf(wrapTwo, ErrInvalidConfig, err)
	}

	err = c.Demand.Validate()
	if err != nil {
		return fmt.Errorf(wrapTwo, ErrInvalidConfig, err)
	}

	return c.validateHost()
}

// validateHost checks what connects the station to this host.
func (c Config) validateHost() error {
	switch {
	case !filepath.IsAbs(c.Dir):
		return fmt.Errorf("%w: Dir %q is not absolute", ErrInvalidConfig, c.Dir)
	case c.EVerestDir != "" && !path.IsAbs(c.EVerestDir):
		return fmt.Errorf("%w: EVerestDir %q is not absolute",
			ErrInvalidConfig, c.EVerestDir)
	case c.Runtime == nil:
		return fmt.Errorf("%w: no Runtime", ErrInvalidConfig)
	case c.Dial == nil:
		return fmt.Errorf("%w: no Dial", ErrInvalidConfig)
	default:
		return nil
	}
}

func (c Config) everestDir() string {
	if c.EVerestDir == "" {
		return c.Dir
	}

	return c.EVerestDir
}

// Station is one virtual charging station. Its methods are safe for
// concurrent use.
type Station struct {
	cfg Config

	// mu guards the fields below. Start does not hold it while EVerest
	// boots, so the other methods answer ErrNotRunning meanwhile.
	mu       sync.Mutex
	starting bool
	bus      Bus
	demand   map[int]carsim.Demand
	cars     map[int]bool // the EVSEs with a car
	stop     context.CancelFunc
	done     chan struct{}
	relay    *relay.Relay
	faults   []FaultAt
	// restart is the last boot after EVerest ended by itself. It is nil
	// without one that runs.
	restart *restart
	// hasEnded tells that the last such boot failed.
	hasEnded atomic.Bool

	// run has the message logs since Start. A reboot does not end it.
	run *ocppfile.Run

	// watchMu guards watchers. Only forward adds events to a watcher, and
	// the goroutine of its Events call passes them on.
	watchMu  sync.Mutex
	watchers map[*watcher]struct{}
}

// New checks the config and returns a stopped station.
func New(cfg Config) (*Station, error) {
	err := cfg.validate()
	if err != nil {
		return nil, err
	}

	return &Station{
		cfg:      cfg,
		mu:       sync.Mutex{},
		starting: false,
		hasEnded: atomic.Bool{},
		bus:      nil,
		demand:   map[int]carsim.Demand{},
		cars:     map[int]bool{},
		stop:     nil,
		done:     nil,
		relay:    nil,
		faults:   nil,
		restart:  nil,
		run:      nil,
		watchMu:  sync.Mutex{},
		watchers: map[*watcher]struct{}{},
	}, nil
}

// Profile returns the station profile.
func (s *Station) Profile() profile.Profile {
	return s.cfg.Profile
}

// Start powers the station on: it renders the EVerest files into Dir,
// starts EVerest, connects to its broker and waits until every EVSE is up:
// the EVerest API modules report ready and every EVSE reports [Enabled],
// or [Disabled] when the CSMS made it Inoperative before a restart.
// EVerest reports one of them at boot (docs/upstream.md); a version that
// reported neither would make Start wait until ctx ends. ctx bounds the
// whole start; give it a minute or more, since EVerest takes tens of
// seconds to boot.
//
// When the CSMS sends a Reset, EVerest ends, and the station boots again by
// itself. That is as after [Station.Reboot]: no car is plugged in, and the
// channels of [Station.Events] close. Until every EVSE is up again, the other
// methods answer [ErrNotRunning]. The same happens when EVerest ends for
// another reason. A station that is not up within 5 minutes is stopped.
//
// Start applies every setting of the profile. When they are not those of the
// last start in this folder, EVerest forgets what the CSMS configured.
func (s *Station) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.bus != nil || s.starting {
		s.mu.Unlock()

		return ErrRunning
	}

	s.starting = true
	s.hasEnded.Store(false)
	s.run = ocppfile.NewRun(s.logDir())
	s.mu.Unlock()

	err := s.writeCertificates()
	if err == nil {
		err = s.openRelay(ctx)
	}

	if err != nil {
		return s.finishStart(err)
	}

	return s.finishStart(s.boot(ctx))
}

// HasEnded reports whether EVerest ended by itself and did not come back, so
// the station does not run although nobody stopped it. The next Start clears
// it.
func (s *Station) HasEnded(context.Context) bool { return s.hasEnded.Load() }

// Stop powers the station off. It keeps the station folder, which holds
// the logs and the OCPP databases, so the next Start boots the same
// station again. It also ends a restart after a Reset.
func (s *Station) Stop(ctx context.Context) error {
	wasRestarting, err := s.lockIdle(ctx, (*restart).cut)
	if err != nil {
		return err
	}
	defer s.mu.Unlock()

	switch {
	case s.bus != nil:
	case wasRestarting:
		s.hasEnded.Store(false) // this stop ended the restart

		return nil // it ended without a station
	default:
		return ErrNotRunning
	}

	err = s.halt(ctx)
	s.endMessages() // after the last message that EVerest logs
	s.closeRelay()

	return err
}

// Reboot cuts the power of the station and starts it again, with its
// folder as it is. It returns once every EVSE is up, as [Station.Start]
// does, and ctx bounds all of it. No car is plugged in afterwards, since
// the simulated car restarts too. The channels of [Station.Events] close;
// those of [Station.Messages] go on. When Reboot fails, the station is
// stopped, except for [ErrNotRunning], which changes nothing.
func (s *Station) Reboot(ctx context.Context) error {
	_, err := s.lockIdle(ctx, func(*restart) {})
	if err != nil {
		return err
	}

	if s.bus == nil {
		s.mu.Unlock()

		return ErrNotRunning
	}

	s.starting = true
	err = s.halt(ctx)
	s.mu.Unlock()

	if err != nil {
		return s.finishStart(err)
	}

	return s.finishStart(s.boot(ctx))
}

// PlugIn connects a car to the EVSE. The car charges once the session is
// authorized.
func (s *Station) PlugIn(evse int) error {
	err := s.checkEVSE(evse)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cfg.Profile.IsDC() {
		return s.moveCar(evse, carsim.PlugInDC(evse), true)
	}

	cmd, err := carsim.PlugIn(evse, s.currentDemand(evse))
	if err != nil {
		return fmt.Errorf(wrapStation, err)
	}

	return s.moveCar(evse, cmd, true)
}

// Unplug disconnects the car from the EVSE.
func (s *Station) Unplug(evse int) error {
	err := s.checkEVSE(evse)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cfg.Profile.IsDC() {
		return s.moveCar(evse, carsim.UnplugDC(evse), false)
	}

	return s.moveCar(evse, carsim.Unplug(evse), false)
}

// SetDemand changes the power the car at the EVSE draws. A car plugged in
// later at that EVSE draws it too. Without a car it is only for that later
// one. A DC charger gives [ErrDCDemand].
func (s *Station) SetDemand(evse int, demand carsim.Demand) error {
	err := s.checkEVSE(evse)
	if err != nil {
		return err
	}

	if s.cfg.Profile.IsDC() {
		return ErrDCDemand
	}

	cmd, err := carsim.SetDemand(evse, s.fit(demand))
	if err != nil {
		return fmt.Errorf(wrapStation, err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.bus == nil {
		return ErrNotRunning
	}

	err = s.tellCar(evse, cmd)
	if err != nil {
		return err
	}

	s.demand[evse] = demand

	return nil
}

// Pause makes the car at the EVSE stop drawing power while it stays
// plugged in. Without a car it does nothing.
func (s *Station) Pause(evse int) error {
	err := s.checkEVSE(evse)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cfg.Profile.IsDC() {
		return s.tellCar(evse, carsim.PauseDC(evse))
	}

	return s.tellCar(evse, carsim.Pause(evse))
}

// Resume makes a paused car at the EVSE draw its demand again. Without a car
// it does nothing.
func (s *Station) Resume(evse int) error {
	err := s.checkEVSE(evse)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cfg.Profile.IsDC() {
		return s.tellCar(evse, carsim.ResumeDC(evse))
	}

	cmd, err := carsim.SetDemand(evse, s.currentDemand(evse))
	if err != nil {
		return fmt.Errorf(wrapStation, err)
	}

	return s.tellCar(evse, cmd)
}

// CarFault makes the car at the EVSE leak current to earth, so the residual
// current device of the station reports an error. The car stays plugged
// in: [Station.Unplug] ends the fault. Without a car it does nothing.
func (s *Station) CarFault(evse int) error {
	err := s.checkEVSE(evse)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return s.tellCar(evse, carsim.Fault(evse))
}

// PresentToken shows an identification token at the EVSE, as a driver
// holds an RFID card to the reader. EVerest then authorizes it, locally or
// with the CSMS, as its OCPP settings say.
func (s *Station) PresentToken(evse int, token Token) error {
	err := s.checkEVSE(evse)
	if err != nil {
		return err
	}

	err = token.Validate()
	if err != nil {
		return err
	}

	payload, err := json.Marshal(providedIDToken{
		IDToken:           idToken(token),
		AuthorizationType: authorizationRFID,
		Connectors:        []int{evse},
	})
	if err != nil {
		return fmt.Errorf(wrapStation, err)
	}

	return s.publish(mqtt.APITopic(mqtt.AuthTokenProviderAPI, tokenModule,
		mqtt.ModuleToEverest, providedToken), payload)
}

// moveCar plugs a car in or out, and remembers whether one is there. The
// caller holds mu.
func (s *Station) moveCar(evse int, cmd carsim.Command, isThere bool) error {
	err := s.command(cmd.Topic, []byte(cmd.Payload))
	if err != nil {
		return err
	}

	s.cars[evse] = isThere

	return nil
}

// tellCar sends a command to the car at an EVSE, if one is there: the
// simulated car would take the command for a car that is there. The caller
// holds mu.
func (s *Station) tellCar(evse int, cmd carsim.Command) error {
	if s.bus != nil && !s.cars[evse] {
		return nil
	}

	return s.command(cmd.Topic, []byte(cmd.Payload))
}

// finishStart cleans up after a start or a reboot that gave err. Without an
// error, connect has ended the start, and another one can run by now.
func (s *Station) finishStart(err error) error {
	if err == nil {
		return nil
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.starting = false
	s.endMessages()
	s.closeRelay()

	return err
}

// boot starts EVerest and connects to it. EVerest can end before it is ready,
// as after an early Reset from the CSMS. Then boot starts it again, until ctx
// ends.
func (s *Station) boot(ctx context.Context) error {
	err := s.writeFiles()
	if err != nil {
		return err
	}

	for {
		err = s.bootOnce(ctx)
		if !errors.Is(err, errExited) {
			return err
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("%w: %w: %w", ErrNotReady, ctx.Err(), err)
		case <-time.After(dialRetry):
		}
	}
}

// bootOnce starts EVerest and connects to it. It returns errExited when
// EVerest ended meanwhile.
func (s *Station) bootOnce(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	exited := make(chan struct{})

	err := s.cfg.Runtime.Start(ctx, backend.Station{
		Name:      s.name(),
		ConfigDir: s.cfg.Dir,
		Env:       s.environment(),
		Links:     render.Links(s.cfg.Profile),
		OnExit: func() {
			close(exited)
			cancel()
		},
	})
	if err != nil {
		return fmt.Errorf("station: start EVerest: %w", err)
	}

	err = s.connect(ctx, exited)
	if err == nil {
		return nil
	}

	s.stopRuntime(ctx)

	select {
	case <-exited:
		return errExited
	default:
		return err
	}
}

// endMessages ends the message streams once. The caller holds mu.
func (s *Station) endMessages() {
	if s.run != nil {
		s.run.End()
		s.run = nil
	}
}

// halt stops EVerest. The caller holds mu and has checked bus.
func (s *Station) halt(ctx context.Context) error {
	_ = s.bus.Close() // the runtime stop below is what matters
	s.bus = nil
	clear(s.cars) // the simulated car restarts too
	s.faults = nil
	s.stop()
	<-s.done

	err := s.cfg.Runtime.Stop(ctx, s.name())
	if err != nil {
		return fmt.Errorf("station: stop EVerest: %w", err)
	}

	return nil
}

// connect dials the broker, retrying while EVerest starts, subscribes to
// the events, waits for the ready heartbeats and starts forward. That ends
// the start: the station is running. When exited closes later, it restarts.
func (s *Station) connect(
	ctx context.Context, exited <-chan struct{},
) error {
	bus, err := s.dial(ctx)
	if err != nil {
		return err
	}

	beats, err := bus.Subscribe(ctx, mqtt.APITopic(anyLevel, anyLevel,
		mqtt.EverestToModule, heartbeat))
	if err != nil {
		_ = bus.Close() // the subscribe error is reported

		return fmt.Errorf(wrapStation, err)
	}

	events, err := bus.Subscribe(ctx, mqtt.APITopic(
		mqtt.EvseManagerConsumerAPI, anyLevel, mqtt.EverestToModule,
		sessionEvent))
	if err != nil {
		_ = bus.Close() // the subscribe error is reported

		return fmt.Errorf(wrapStation, err)
	}

	err = s.awaitReady(ctx, beats, events)
	if err != nil {
		_ = bus.Close() // the readiness error is reported

		return err
	}

	// The forward loop outlives Start's ctx; Stop ends it.
	loopCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	done := make(chan struct{})

	s.mu.Lock()
	s.bus = bus
	s.starting = false
	s.stop = cancel
	s.done = done
	s.mu.Unlock()

	go s.forward(loopCtx, beats, events, done)
	go s.awaitExit(loopCtx, exited)

	return nil
}

// dial returns the [Bus] that Config.Dial makes.
//
//nolint:ireturn // Bus is the station's port to the broker
func (s *Station) dial(ctx context.Context) (Bus, error) {
	for {
		bus, err := s.cfg.Dial(ctx)
		if err == nil {
			return bus, nil
		}

		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("%w: %w: broker: %w", ErrNotReady,
				ctx.Err(), err)
		case <-time.After(dialRetry):
		}
	}
}

// awaitReady waits until EVerest can take a session at every EVSE: a
// heartbeat of token_api and of every evse_api_N, which the API modules
// start in ready(), and an Enabled session event of every EVSE. The
// simulated car (EvManager) only takes commands after its own ready(), so
// the heartbeats alone are too early; EvseManager reports Enabled once
// OCPP lets the EVSE charge, which is later.
func (s *Station) awaitReady(
	ctx context.Context,
	beats, events <-chan mqtt.Message,
) error {
	waiting := map[string]bool{
		mqtt.APITopic(mqtt.AuthTokenProviderAPI, tokenModule,
			mqtt.EverestToModule, heartbeat): true,
	}

	for evse := firstEVSE; evse <= s.cfg.Profile.EVSEs; evse++ {
		waiting[mqtt.APITopic(mqtt.EvseManagerConsumerAPI, evseModule(evse),
			mqtt.EverestToModule, heartbeat)] = true
		waiting[enabledKey(evse)] = true
	}

	for len(waiting) > noneLeft {
		key, err := nextReady(ctx, beats, events)
		if err != nil {
			return err
		}

		delete(waiting, key)
	}

	return nil
}

// nextReady returns the readiness key of the next message: the topic of a
// heartbeat, the [enabledKey] of an Enabled event, or "" for another
// event.
func nextReady(
	ctx context.Context,
	beats, events <-chan mqtt.Message,
) (string, error) {
	var (
		msg  mqtt.Message
		open bool
	)

	select {
	case msg, open = <-beats:
		if open {
			return msg.Topic, nil
		}
	case msg, open = <-events:
		if open {
			return enabledOf(msg), nil
		}
	case <-ctx.Done():
		return "", fmt.Errorf(wrapTwo, ErrNotReady, ctx.Err())
	}

	return "", fmt.Errorf("%w: broker connection lost", ErrNotReady)
}

func (s *Station) stopRuntime(startCtx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(startCtx),
		stopWait)
	defer cancel()

	_ = s.cfg.Runtime.Stop(ctx, s.name()) // the start error is reported
}

func (s *Station) name() string {
	return clientPrefix + s.cfg.Profile.StationID
}

func (s *Station) writeFiles() error {
	files, err := render.Render(s.cfg.Profile, s.cfg.everestDir())
	if err != nil {
		return fmt.Errorf(wrapStation, err)
	}

	err = errors.Join(os.MkdirAll(s.cfg.Dir, dirMode),
		s.forgetSettings(files), s.removeSettings(files))
	if err != nil {
		return fmt.Errorf(wrapStation, err)
	}

	for name, data := range files {
		err = s.replace(name, data)
		if err != nil {
			return fmt.Errorf(wrapStation, err)
		}
	}

	return nil
}

// publish sends one message on the running station's bus.
func (s *Station) publish(topic string, payload []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.command(topic, payload)
}

// command publishes a message. The caller holds mu.
func (s *Station) command(topic string, payload []byte) error {
	if s.bus == nil {
		return ErrNotRunning
	}

	err := s.bus.Publish(topic, payload)
	if err != nil {
		return fmt.Errorf(wrapStation, err)
	}

	return nil
}

func (s *Station) checkEVSE(evse int) error {
	if evse < firstEVSE || evse > s.cfg.Profile.EVSEs {
		return fmt.Errorf("%w: %d of %d", ErrNoEVSE, evse, s.cfg.Profile.EVSEs)
	}

	return nil
}

// currentDemand returns what the car at an EVSE draws: the last SetDemand,
// or the configured demand. The caller holds mu.
func (s *Station) currentDemand(evse int) carsim.Demand {
	demand, ok := s.demand[evse]
	if !ok {
		demand = s.cfg.Demand
	}

	return s.fit(demand)
}

// fit returns the demand as an EVSE with one phase allows it: a car that can
// use three phases then draws from one.
func (s *Station) fit(demand carsim.Demand) carsim.Demand {
	if s.cfg.Profile.PhaseCount() == profile.SinglePhase &&
		demand.Phases == carsim.ThreePhases {
		demand.Phases = carsim.SinglePhase
	}

	return demand
}

// enabledOf returns the [enabledKey] of an Enabled or Disabled event, or
// "". Disabled counts: an EVSE that the CSMS made Inoperative (OCPP 1.6
// section 5.2) stays so across a reboot, and is ready all the same.
func enabledOf(msg mqtt.Message) string {
	event, ok := parseEvent(msg)
	if !ok || (event.Name != Enabled && event.Name != Disabled) {
		return ""
	}

	return enabledKey(event.EVSE)
}

// enabledKey names the Enabled event of an EVSE in awaitReady's set.
func enabledKey(evse int) string {
	return fmt.Sprintf("%s/%d", Enabled, evse)
}

func evseModule(evse int) string {
	return fmt.Sprintf("%s%d", evseModulePfx, evse)
}
