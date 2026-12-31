// SPDX-License-Identifier: MIT

package server

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/evcorehq/virtual-evse/backend"
	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/chance"
	"github.com/evcorehq/virtual-evse/fault"
	"github.com/evcorehq/virtual-evse/fleet"
	"github.com/evcorehq/virtual-evse/machine"
	"github.com/evcorehq/virtual-evse/pace"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/script"
	"github.com/evcorehq/virtual-evse/station"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// APIVersion is the version of the gRPC API, the package name of the
// .proto file.
const APIVersion = "v1"

// ErrNoNewStation is the error [New] wraps when [Config] has no
// NewStation.
var ErrNoNewStation = errors.New("server: no NewStation")

// Station is one charging station that the server drives.
// [station.Station] runs it on this host, and container.Station in a
// container of its own.
//
//nolint:interfacebloat // one method per physical event
type Station interface {
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
	PlugIn(evse int) error
	Unplug(evse int) error
	SetDemand(evse int, demand carsim.Demand) error
	Pause(evse int) error
	Resume(evse int) error
	CarFault(evse int) error
	RaiseFault(evse int, kind fault.Fault) error
	ClearFault(evse int, kind fault.Fault) error
	Faults() ([]station.FaultAt, error)
	NetworkDown() error
	DegradeNetwork(network station.Network) error
	NetworkState() (station.NetworkState, error)
	NetworkUp() error
	PresentToken(evse int, token station.Token) error
	Reboot(ctx context.Context) error
	HasEnded(ctx context.Context) bool
	Events(ctx context.Context) (<-chan station.Event, error)
	Messages(ctx context.Context) (<-chan station.Message, error)
}

var _ Station = (*station.Station)(nil)

// Setup describes a station to build.
type Setup struct {
	// Profile is the station profile.
	Profile profile.Profile
	// Demand is the power a newly plugged-in car draws.
	Demand carsim.Demand
	// Folder is the folder inside the data folder that holds the folder of
	// the station. Empty means the data folder itself. Each fleet has one
	// of its own, so its stations are new.
	Folder string
	// Relay lets NetworkDown cut the connection to the CSMS, as in
	// [station.Config]. Every station of a fleet has it.
	Relay bool
}

// NewStationFunc builds a stopped station. It returns the error of
// station.New.
type NewStationFunc func(setup Setup) (Station, error)

// Config is what a server needs.
type Config struct {
	// NewStation builds each station the server starts.
	NewStation NewStationFunc
	// Machine returns the load of the machine that runs the stations. It
	// limits a fleet to a safe number of stations. Without it a fleet has
	// no such limit, and one station when the plan has no number.
	Machine func(ctx context.Context) (machine.Load, error)
}

// Server implements vevseapi.StationServiceServer and
// vevseapi.FleetServiceServer. Its methods are safe for concurrent use.
type Server struct {
	vevseapi.UnimplementedStationServiceServer
	vevseapi.UnimplementedFleetServiceServer

	newStation NewStationFunc
	machine    func(ctx context.Context) (machine.Load, error)

	mu       sync.Mutex
	stations map[string]*entry
	fleet    *fleetRun // nil without a fleet
}

// entry is one station; ready is false while it starts.
type entry struct {
	station Station
	setup   Setup
	ready   bool
	inFleet bool // the fleet started it, not a client
	// isRebooting tells that Reboot runs. It stops the station and starts
	// it again.
	isRebooting bool
	// rebooted closes at the end of the last reboot. It is nil without one.
	rebooted chan struct{}
	// isUnwanted tells that the station is to stop. No reboot begins any
	// more. A start or a reboot that already runs stops it at its end.
	isUnwanted bool
	// isLeft tells that a stop failed, so a part of it may still run.
	isLeft bool
}

var (
	_ vevseapi.StationServiceServer = (*Server)(nil)
	_ vevseapi.FleetServiceServer   = (*Server)(nil)
)

// New returns a server that runs no station yet.
func New(cfg Config) (*Server, error) {
	if cfg.NewStation == nil {
		return nil, ErrNoNewStation
	}

	return &Server{
		UnimplementedStationServiceServer: vevseapi.
			UnimplementedStationServiceServer{},
		UnimplementedFleetServiceServer: vevseapi.
			UnimplementedFleetServiceServer{},
		newStation: cfg.NewStation,
		machine:    cfg.Machine,
		mu:         sync.Mutex{},
		stations:   map[string]*entry{},
		fleet:      nil,
	}, nil
}

// GetVersion returns [APIVersion].
func (*Server) GetVersion(
	context.Context,
	*vevseapi.GetVersionRequest,
) (*vevseapi.GetVersionResponse, error) {
	return &vevseapi.GetVersionResponse{ApiVersion: APIVersion}, nil
}

// StartStation builds the station and starts it. The call returns once
// every EVSE is up, or when its deadline ends.
func (s *Server) StartStation(
	ctx context.Context,
	req *vevseapi.StartStationRequest,
) (*vevseapi.StartStationResponse, error) {
	_, err := s.launch(ctx, Setup{
		Profile: profileOf(req.GetProfile()),
		Demand:  demandOf(req.GetDemand()),
		Folder:  "",
		Relay:   req.GetRelay(),
	}, false)
	if err != nil {
		return nil, err
	}

	return &vevseapi.StartStationResponse{}, nil
}

// StopStation stops the station and forgets it. After an error the server
// still knows the station, so that the client can try again.
func (s *Server) StopStation(
	ctx context.Context,
	req *vevseapi.StopStationRequest,
) (*vevseapi.StopStationResponse, error) {
	found, err := s.lookup(req.GetStationId())
	if err != nil {
		return nil, err
	}

	err = s.stop(ctx, req.GetStationId(), found)
	if err != nil {
		return nil, statusOf(err)
	}

	return &vevseapi.StopStationResponse{}, nil
}

// The states of a station in ListStations.
const (
	stateStarting  = "starting"
	stateRunning   = "running"
	stateRebooting = "rebooting"
	// stateStuck means that a stop failed.
	stateStuck = "stuck"
	// stateStopped means that EVerest ended by itself and did not come back.
	stateStopped = "stopped"
)

// endedLimit bounds how long the stations have to say whether they ended. One
// in a container can hang, and the list must not wait for it.
const endedLimit = 500 * time.Millisecond

// ListStations returns every station that the server knows, by identity.
func (s *Server) ListStations(
	ctx context.Context, _ *vevseapi.ListStationsRequest,
) (*vevseapi.ListStationsResponse, error) {
	list, running := s.list()

	ctx, cancel := context.WithTimeout(ctx, endedLimit)
	defer cancel()

	var asking sync.WaitGroup
	for info, vevse := range running {
		asking.Go(func() {
			if hasEnded(ctx, vevse) {
				info.State = stateStopped
			}
		})
	}

	asking.Wait()

	return &vevseapi.ListStationsResponse{Stations: list}, nil
}

// hasEnded asks the station whether it ended, until ctx ends. A container that
// stops can hold the answer back for longer.
func hasEnded(ctx context.Context, vevse Station) bool {
	const one = 1 // a late answer goes there, and nobody reads it

	answer := make(chan bool, one)

	go func() { answer <- vevse.HasEnded(ctx) }()

	select {
	case ended := <-answer:
		return ended
	case <-ctx.Done():
		return false
	}
}

// state says what the station does. The caller holds mu of the server.
func (e *entry) state() string {
	switch {
	case !e.ready:
		return stateStarting
	case e.isRebooting:
		return stateRebooting
	case e.isLeft:
		return stateStuck
	default:
		return stateRunning
	}
}

// PlugIn connects a car to the EVSE.
func (s *Server) PlugIn(
	_ context.Context,
	req *vevseapi.PlugInRequest,
) (*vevseapi.PlugInResponse, error) {
	err := s.call(req.GetStationId(), func(vevse Station) error {
		return vevse.PlugIn(int(req.GetEvse()))
	})

	return &vevseapi.PlugInResponse{}, err
}

// Unplug disconnects the car from the EVSE.
func (s *Server) Unplug(
	_ context.Context,
	req *vevseapi.UnplugRequest,
) (*vevseapi.UnplugResponse, error) {
	err := s.call(req.GetStationId(), func(vevse Station) error {
		return vevse.Unplug(int(req.GetEvse()))
	})

	return &vevseapi.UnplugResponse{}, err
}

// SetDemand changes the power the car at the EVSE draws.
func (s *Server) SetDemand(
	_ context.Context,
	req *vevseapi.SetDemandRequest,
) (*vevseapi.SetDemandResponse, error) {
	err := s.call(req.GetStationId(), func(vevse Station) error {
		return vevse.SetDemand(int(req.GetEvse()), demandOf(req.GetDemand()))
	})

	return &vevseapi.SetDemandResponse{}, err
}

// Pause makes the car at the EVSE stop drawing power.
func (s *Server) Pause(
	_ context.Context,
	req *vevseapi.PauseRequest,
) (*vevseapi.PauseResponse, error) {
	err := s.call(req.GetStationId(), func(vevse Station) error {
		return vevse.Pause(int(req.GetEvse()))
	})

	return &vevseapi.PauseResponse{}, err
}

// Resume makes a paused car draw its demand again.
func (s *Server) Resume(
	_ context.Context,
	req *vevseapi.ResumeRequest,
) (*vevseapi.ResumeResponse, error) {
	err := s.call(req.GetStationId(), func(vevse Station) error {
		return vevse.Resume(int(req.GetEvse()))
	})

	return &vevseapi.ResumeResponse{}, err
}

// PresentToken shows a token at the EVSE.
func (s *Server) PresentToken(
	_ context.Context,
	req *vevseapi.PresentTokenRequest,
) (*vevseapi.PresentTokenResponse, error) {
	token := station.Token{
		Value: req.GetToken().GetValue(),
		Type:  req.GetToken().GetType(),
	}

	err := s.call(req.GetStationId(), func(vevse Station) error {
		return vevse.PresentToken(int(req.GetEvse()), token)
	})

	return &vevseapi.PresentTokenResponse{}, err
}

// CarFault makes the car at the EVSE leak current to earth.
func (s *Server) CarFault(
	_ context.Context,
	req *vevseapi.CarFaultRequest,
) (*vevseapi.CarFaultResponse, error) {
	err := s.call(req.GetStationId(), func(vevse Station) error {
		return vevse.CarFault(int(req.GetEvse()))
	})

	return &vevseapi.CarFaultResponse{}, err
}

// NetworkDown cuts the connection of the station to its CSMS.
func (s *Server) NetworkDown(
	_ context.Context,
	req *vevseapi.NetworkDownRequest,
) (*vevseapi.NetworkDownResponse, error) {
	err := s.call(req.GetStationId(), Station.NetworkDown)

	return &vevseapi.NetworkDownResponse{}, err
}

// NetworkUp brings the connection back.
func (s *Server) NetworkUp(
	_ context.Context,
	req *vevseapi.NetworkUpRequest,
) (*vevseapi.NetworkUpResponse, error) {
	err := s.call(req.GetStationId(), Station.NetworkUp)

	return &vevseapi.NetworkUpResponse{}, err
}

// RebootStation cuts the power of the station and starts it again. A
// station that does not come back is stopped and forgotten. When that fails
// too, the server still knows the station, so that the client can stop it.
func (s *Server) RebootStation(
	ctx context.Context,
	req *vevseapi.RebootStationRequest,
) (*vevseapi.RebootStationResponse, error) {
	found, err := s.lookup(req.GetStationId())
	if err != nil {
		return nil, err
	}

	return &vevseapi.RebootStationResponse{},
		s.reboot(ctx, req.GetStationId(), found)
}

// WatchMessages streams the station's OCPP-J messages until the client
// cancels or the station stops.
func (s *Server) WatchMessages(
	req *vevseapi.WatchMessagesRequest,
	stream vevseapi.StationService_WatchMessagesServer,
) error {
	found, err := s.lookup(req.GetStationId())
	if err != nil {
		return err
	}

	messages, err := found.station.Messages(stream.Context())
	if err != nil {
		return statusOf(err)
	}

	err = stream.SendHeader(nil)
	if err != nil {
		return err //nolint:wrapcheck // a gRPC status already
	}

	for msg := range messages {
		err = stream.Send(&vevseapi.WatchMessagesResponse{
			Time: stampOf(msg.Time), Sent: msg.Sent, Text: msg.Text,
		})
		if err != nil {
			return err //nolint:wrapcheck // a gRPC status already
		}
	}

	return nil
}

// WatchEvents streams the station's session events until the client
// cancels or the station stops.
func (s *Server) WatchEvents(
	req *vevseapi.WatchEventsRequest,
	stream vevseapi.StationService_WatchEventsServer,
) error {
	found, err := s.lookup(req.GetStationId())
	if err != nil {
		return err
	}

	events, err := found.station.Events(stream.Context())
	if err != nil {
		return statusOf(err)
	}

	// The header tells the client that it misses no event from now on.
	err = stream.SendHeader(nil)
	if err != nil {
		return err //nolint:wrapcheck // a gRPC status already
	}

	for event := range events {
		err = stream.Send(eventOf(event))
		if err != nil {
			return err //nolint:wrapcheck // a gRPC status already
		}
	}

	return nil
}

// stopTogether is how many stations StopAll stops at the same time.
const stopTogether = 16

// StopAll ends the fleet, stops every running station and forgets it. A
// station that is starting is stopped as soon as it is up. StopAll returns
// the first error, after it has tried every station.
func (s *Server) StopAll(ctx context.Context) error {
	s.mu.Lock()
	run := s.fleet
	s.fleet = nil
	s.mu.Unlock()

	run.end()

	s.mu.Lock()
	running := maps.Clone(s.stations)
	s.mu.Unlock()

	return s.stopEach(ctx, running)
}

// list returns every station, and those that run as far as the server knows.
func (s *Server) list() (
	[]*vevseapi.StationInfo, map[*vevseapi.StationInfo]Station,
) {
	s.mu.Lock()
	defer s.mu.Unlock()

	list := make([]*vevseapi.StationInfo, unsetCount, len(s.stations))
	running := map[*vevseapi.StationInfo]Station{}

	for _, stationID := range slices.Sorted(maps.Keys(s.stations)) {
		found := s.stations[stationID]
		info := &vevseapi.StationInfo{
			StationId:   stationID,
			OcppVersion: string(found.setup.Profile.OCPPVersion),
			State:       found.state(),
			Evses:       number(found.setup.Profile.EVSEs),
			Relay:       found.setup.Relay,
			InFleet:     found.inFleet,
		}
		list = append(list, info)

		if info.GetState() == stateRunning {
			running[info] = found.station
		}
	}

	return list, running
}

// stopEach stops the stations, some at a time, and forgets them. It keeps
// those that it could not stop.
func (s *Server) stopEach(
	ctx context.Context, running map[string]*entry,
) error {
	turns := make(chan struct{}, stopTogether)
	results := make(chan error, len(running))

	for stationID, found := range running {
		go func() {
			turns <- struct{}{}

			results <- s.discard(ctx, stationID, found)

			<-turns
		}()
	}

	var first error

	for range running {
		err := <-results
		if first == nil {
			first = statusOf(err)
		}
	}

	return first
}

// discard stops a station and forgets it, also when it does not run. One that
// starts or reboots is stopped as soon as it is up.
func (s *Server) discard(
	ctx context.Context, stationID string, found *entry,
) error {
	s.mu.Lock()
	found.isUnwanted = true
	isBusy := !found.ready || found.isRebooting
	s.mu.Unlock()

	if isBusy {
		return nil
	}

	err := s.stop(ctx, stationID, found)
	if errors.Is(err, station.ErrNotRunning) {
		s.release(stationID, found)

		return nil
	}

	return err
}

// reboot reboots a station, unless it is to stop or an earlier stop failed.
// When it is to stop in the meantime, or does not come back, reboot stops
// it. The error is a gRPC status.
func (s *Server) reboot(
	ctx context.Context, stationID string, found *entry,
) error {
	s.mu.Lock()

	isRefused := found.isUnwanted || found.isLeft || found.isRebooting
	if isRefused {
		s.mu.Unlock()

		return statusOf(station.ErrNotRunning)
	}

	rebooted := make(chan struct{})
	defer close(rebooted)

	found.isRebooting, found.rebooted = true, rebooted
	s.mu.Unlock()

	err := statusOf(found.station.Reboot(ctx))

	s.mu.Lock()
	found.isRebooting = false
	isUnwanted := found.isUnwanted
	s.mu.Unlock()

	if isUnwanted {
		return s.giveUp(ctx, stationID, found)
	}

	// FailedPrecondition: it did not run, so nothing changed.
	if err != nil && status.Code(err) != codes.FailedPrecondition {
		ctx, cancel := context.WithTimeout(
			context.WithoutCancel(ctx), stopLimit)
		defer cancel()

		// The reboot error is reported.
		_ = s.discard(ctx, stationID, found)
	}

	return err
}

// member is a station of a fleet. The server knows when the fleet reboots it.
type member struct {
	Station

	reboot func(ctx context.Context) error
}

// Reboot reboots the station.
func (m *member) Reboot(ctx context.Context) error { return m.reboot(ctx) }

// stop stops a station and forgets it, also when it had ended by itself and did
// not come back. After an error the server still knows it. A station that
// reboots does not run for a while, so then that is an error too, unless an
// earlier stop failed.
func (s *Server) stop(
	ctx context.Context, stationID string, found *entry,
) error {
	s.mu.Lock()
	wasRebooting, lastReboot := found.isRebooting, found.rebooted
	s.mu.Unlock()

	err := found.station.Stop(ctx)

	s.mu.Lock()
	wasLeft := found.isLeft
	// Each reboot has a channel of its own.
	hasEnded := !wasRebooting && found.rebooted == lastReboot
	found.isLeft = err != nil && !errors.Is(err, station.ErrNotRunning)
	s.mu.Unlock()

	isGone := (wasLeft || hasEnded) && errors.Is(err, station.ErrNotRunning)
	if err != nil && !isGone {
		return err //nolint:wrapcheck // the caller makes it a status
	}

	s.release(stationID, found)

	return nil
}

// launch builds a station, records it and starts it. Its error is a gRPC
// status. A reboot of the station that it returns is one that the server
// knows.
//
//nolint:ireturn // the backends share this interface
func (s *Server) launch(
	ctx context.Context, setup Setup, inFleet bool,
) (Station, error) {
	stationID := setup.Profile.StationID

	vevse, err := s.newStation(setup)
	if err != nil {
		return nil, statusOf(err)
	}

	found := &entry{
		station: vevse, setup: setup, ready: false, inFleet: inFleet,
		rebooted: nil, isRebooting: false, isUnwanted: false, isLeft: false,
	}

	err = s.reserve(stationID, found)
	if err != nil {
		return nil, err
	}

	err = vevse.Start(ctx)
	if err != nil {
		s.release(stationID, found)

		return nil, statusOf(err)
	}

	if !s.confirm(found) {
		return nil, s.giveUp(ctx, stationID, found)
	}

	return &member{
		Station: vevse, reboot: func(ctx context.Context) error {
			return s.reboot(ctx, stationID, found)
		},
	}, nil
}

// confirm marks a station as started. It returns false when the station was
// to stop in the meantime, as StopAll wants.
func (s *Server) confirm(found *entry) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	found.ready = true

	return !found.isUnwanted
}

// giveUp stops a station that was to stop while it started or rebooted, and
// returns the status of that call.
func (s *Server) giveUp(
	ctx context.Context, stationID string, found *entry,
) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopLimit)
	defer cancel()

	err := s.discard(ctx, stationID, found)
	if err != nil {
		return status.Errorf(codes.Aborted, "station %s was stopped while "+
			"it started or rebooted, and still runs: %v", stationID, err)
	}

	return status.Errorf(codes.Aborted,
		"station %s was stopped while it started or rebooted", stationID)
}

// reserve records a starting station, unless one of that identity runs.
func (s *Server) reserve(stationID string, starting *entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.stations[stationID]; ok {
		return status.Errorf(codes.AlreadyExists, "station %s runs",
			stationID)
	}

	s.stations[stationID] = starting

	return nil
}

// release forgets a station, unless another one has its identity by now.
func (s *Server) release(stationID string, found *entry) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.stations[stationID] == found {
		delete(s.stations, stationID)
	}
}

// lookup returns a started station.
func (s *Server) lookup(stationID string) (*entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	found, ok := s.stations[stationID]
	switch {
	case !ok:
		return nil, status.Errorf(codes.NotFound, "no station %s", stationID)
	case !found.ready:
		return nil, status.Errorf(codes.FailedPrecondition,
			"station %s is starting", stationID)
	default:
		return found, nil
	}
}

// call runs one station method and maps its error.
func (s *Server) call(
	stationID string,
	method func(Station) error,
) error {
	found, err := s.lookup(stationID)
	if err != nil {
		return err
	}

	return statusOf(method(found.station))
}

// statusOf maps a station error to a gRPC status, or returns nil.
func statusOf(err error) error {
	if err == nil {
		return nil
	}

	// A station in a container answers with a status of its own.
	if remote, ok := status.FromError(err); ok {
		return remote.Err() //nolint:wrapcheck // a gRPC status
	}

	code := codes.Internal

	switch {
	case errors.Is(err, station.ErrInvalidConfig),
		errors.Is(err, station.ErrNoEVSE),
		errors.Is(err, station.ErrInvalidToken),
		errors.Is(err, station.ErrInvalidNetwork),
		errors.Is(err, fault.ErrUnknown),
		errors.Is(err, carsim.ErrInvalidDemand),
		errors.Is(err, profile.ErrInvalidProfile),
		errors.Is(err, fleet.ErrInvalidPlan),
		errors.Is(err, fleet.ErrInvalidCA),
		errors.Is(err, fleet.ErrInvalidAction),
		errors.Is(err, script.ErrInvalid),
		errors.Is(err, chance.ErrInvalid),
		errors.Is(err, pace.ErrInvalidSpeed):
		code = codes.InvalidArgument
	case errors.Is(err, station.ErrRunning),
		errors.Is(err, backend.ErrStationExists):
		code = codes.AlreadyExists
	case errors.Is(err, fleet.ErrNoStation):
		code = codes.NotFound
	case errors.Is(err, station.ErrNotRunning),
		errors.Is(err, station.ErrNoRelay),
		errors.Is(err, station.ErrDCDemand),
		errors.Is(err, fleet.ErrNotUp):
		code = codes.FailedPrecondition
	case errors.Is(err, context.Canceled):
		code = codes.Canceled
	case errors.Is(err, station.ErrNotReady),
		errors.Is(err, context.DeadlineExceeded):
		code = codes.DeadlineExceeded
	default:
	}

	return status.Error(code, err.Error()) //nolint:wrapcheck // the status
}

func profileOf(prof *vevseapi.Profile) profile.Profile {
	return profile.Profile{
		OCPPVersion:       profile.Version(prof.GetOcppVersion()),
		StationID:         prof.GetStationId(),
		CSMSURL:           prof.GetCsmsUrl(),
		SecurityProfile:   int(prof.GetSecurityProfile()),
		BasicAuthPassword: prof.GetBasicAuthPassword(),
		EVSEs:             int(prof.GetEvses()),
		ConnectorType:     prof.GetConnectorType(),
		MaxCurrentA:       prof.GetMaxCurrentA(),
		Phases:            int(prof.GetPhases()),
		DCPowerW:          prof.GetDcPowerW(),
		DCVoltageV:        prof.GetDcVoltageV(),
		Vendor:            prof.GetVendor(),
		Model:             prof.GetModel(),
		FirmwareVersion:   prof.GetFirmwareVersion(),
		MeterInterval:     prof.GetMeterInterval().AsDuration(),
		CSMSRootCA:        prof.GetCsmsRootCa(),
		Certificate:       prof.GetCertificate(),
		CertificateKey:    prof.GetCertificateKey(),
		OrganizationName:  prof.GetOrganizationName(),
		CountryName:       prof.GetCountryName(),
	}
}

func demandOf(demand *vevseapi.Demand) carsim.Demand {
	return carsim.Demand{
		CurrentA: demand.GetCurrentA(),
		Phases:   int(demand.GetPhases()),
	}
}

func eventOf(event station.Event) *vevseapi.WatchEventsResponse {
	return &vevseapi.WatchEventsResponse{
		Evse:      int32(event.EVSE), //nolint:gosec // EVSEs are few
		Name:      string(event.Name),
		SessionId: event.SessionID,
		Time:      stampOf(event.Time),
	}
}

// stampOf returns nil for the zero time.
func stampOf(when time.Time) *timestamppb.Timestamp {
	if when.IsZero() {
		return nil
	}

	return timestamppb.New(when)
}
