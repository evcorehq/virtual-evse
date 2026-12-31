//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package server_test

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/internal/testutil"
	"github.com/evcorehq/virtual-evse/machine"
	"github.com/evcorehq/virtual-evse/server"
	"github.com/evcorehq/virtual-evse/station"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// The server tests run the gRPC server in memory (bufconn) on stations
// whose EVerest is replaced by the fakes of internal/testutil
// (docs/testing.md section 1).

const (
	stationID   = "cp001"
	twoEVSEs    = 2
	evse1       = 1
	noSuchEVSE  = 3
	bufferSize  = 1 << 20
	waitLimit   = 5 * time.Second
	maxCurrentA = 32
	carCurrentA = 16
	threePhases = 3
	cardUID     = "AABBCCDD"
	sessionID   = "session-1"
	none        = 0
	one         = 1
	pushEvery   = 10 * time.Millisecond
	secondID    = "cp002"

	// The names of the calls that the tests make more than once.
	plugInCall = "plug in"
	unplugCall = "unplug"
	demandCall = "demand"
)

var errStop = errors.New("no docker")

func testProfile() *vevseapi.Profile {
	return &vevseapi.Profile{
		OcppVersion:       "1.6",
		StationId:         stationID,
		CsmsUrl:           "ws://localhost:8180/",
		SecurityProfile:   none,
		BasicAuthPassword: "",
		Evses:             twoEVSEs,
		ConnectorType:     "cType2",
		MaxCurrentA:       maxCurrentA,
		Phases:            none,
		DcPowerW:          none,
		DcVoltageV:        none,
		Vendor:            "evcore",
		Model:             "virtual-evse",
		FirmwareVersion:   "0.1",
		MeterInterval:     nil,
		CsmsRootCa:        "",
		Certificate:       "",
		CertificateKey:    "",
		OrganizationName:  "",
		CountryName:       "",
	}
}

func testDemand() *vevseapi.Demand {
	return &vevseapi.Demand{CurrentA: carCurrentA, Phases: threePhases}
}

// connect serves a new server in memory and returns a client of its station
// API.
//
//nolint:ireturn // the generated client is an interface
func connect(
	t *testing.T,
) (vevseapi.StationServiceClient, *testutil.Stations, *server.Server) {
	t.Helper()

	conn, stations, srv := dial(t)

	return vevseapi.NewStationServiceClient(conn), stations, srv
}

// dial serves a new server in memory and connects to it.
func dial(
	t *testing.T,
) (*grpc.ClientConn, *testutil.Stations, *server.Server) {
	t.Helper()

	return dialOn(t, nil)
}

// dialOn is dial for a server that measures its machine.
func dialOn(
	t *testing.T,
	load func(ctx context.Context) (machine.Load, error),
) (*grpc.ClientConn, *testutil.Stations, *server.Server) {
	t.Helper()

	stations := testutil.NewStations(t.TempDir())

	srv, err := server.New(server.Config{
		NewStation: stations.New, Machine: load,
	})
	if err != nil {
		t.Fatal(err)
	}

	listener := bufconn.Listen(bufferSize)
	grpcServer := grpc.NewServer()
	vevseapi.RegisterStationServiceServer(grpcServer, srv)
	vevseapi.RegisterFleetServiceServer(grpcServer, srv)

	go func() { _ = grpcServer.Serve(listener) }() // ends with Stop

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(
			func(ctx context.Context, _ string) (net.Conn, error) {
				return listener.DialContext(ctx)
			}),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = conn.Close()
		_ = srv.StopAll(context.Background()) // the test is over

		grpcServer.Stop()
	})

	return conn, stations, srv
}

func codeOf(err error) codes.Code {
	return status.Code(err)
}

func start(t *testing.T, client vevseapi.StationServiceClient) {
	t.Helper()

	_, err := client.StartStation(t.Context(), &vevseapi.StartStationRequest{
		Profile: testProfile(), Demand: testDemand(), Relay: false,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestNew_noNewStation(t *testing.T) {
	t.Parallel()

	_, err := server.New(server.Config{NewStation: nil, Machine: nil})
	if !errors.Is(err, server.ErrNoNewStation) {
		t.Fatalf("got %v, want ErrNoNewStation", err)
	}
}

func TestGetVersion(t *testing.T) {
	t.Parallel()

	client, _, _ := connect(t)

	got, err := client.GetVersion(t.Context(), &vevseapi.GetVersionRequest{})
	if err != nil {
		t.Fatal(err)
	}

	if got.GetApiVersion() != server.APIVersion {
		t.Errorf("got %q", got.GetApiVersion())
	}
}

func TestStartStop(t *testing.T) {
	t.Parallel()

	client, stations, _ := connect(t)
	start(t, client)

	_, err := client.StartStation(t.Context(), &vevseapi.StartStationRequest{
		Profile: testProfile(), Demand: testDemand(), Relay: false,
	})
	if codeOf(err) != codes.AlreadyExists {
		t.Errorf("second start: got %v, want AlreadyExists", err)
	}

	_, err = client.StopStation(t.Context(),
		&vevseapi.StopStationRequest{StationId: stationID})
	if err != nil {
		t.Fatal(err)
	}

	if got := stations.Runtime.Stopped(); len(got) != one {
		t.Errorf("runtime stopped %v", got)
	}

	_, err = client.StopStation(t.Context(),
		&vevseapi.StopStationRequest{StationId: stationID})
	if codeOf(err) != codes.NotFound {
		t.Errorf("second stop: got %v, want NotFound", err)
	}
}

// states returns the state of each station that the server lists.
func states(t *testing.T, srv *server.Server) []string {
	t.Helper()

	got, err := srv.ListStations(t.Context(), &vevseapi.ListStationsRequest{})
	if err != nil {
		t.Fatal(err)
	}

	states := make([]string, none, len(got.GetStations()))
	for _, listed := range got.GetStations() {
		states = append(states, listed.GetStationId()+" "+listed.GetState())
	}

	return states
}

func TestListStations(t *testing.T) {
	t.Parallel()

	client, _, _ := connect(t)
	start(t, client)

	got, err := client.ListStations(t.Context(),
		&vevseapi.ListStationsRequest{})
	if err != nil || len(got.GetStations()) != one {
		t.Fatalf("got %v, %v, want one station", got, err)
	}

	listed, prof := got.GetStations()[none], testProfile()
	if listed.GetStationId() != stationID ||
		listed.GetOcppVersion() != prof.GetOcppVersion() ||
		listed.GetEvses() != prof.GetEvses() || listed.GetInFleet() {
		t.Errorf("listed %v", listed)
	}
}

func TestListStations_states(t *testing.T) {
	t.Parallel()

	srv, slow := slowServer(t, errStop, nil)
	started, rebooted := make(chan error, one), make(chan error, one)

	go func() {
		_, err := srv.StartStation(t.Context(), startRequest())
		started <- err
	}()

	<-slow.starting

	got := states(t, srv)

	close(slow.start)

	err := <-started

	got = append(got, states(t, srv)...)

	slow.hasEnded.Store(true)

	got = append(got, states(t, srv)...)

	slow.hasEnded.Store(false)

	go func() {
		_, err := srv.RebootStation(t.Context(),
			&vevseapi.RebootStationRequest{StationId: stationID})
		rebooted <- err
	}()

	<-slow.rebooting

	got = append(got, states(t, srv)...)

	slow.reboot <- struct{}{}

	err = errors.Join(err, <-rebooted)
	if err != nil {
		t.Fatal(err)
	}

	stop(t, srv) // it fails

	got = append(got, states(t, srv)...)

	want := []string{
		"cp001 starting", "cp001 running", "cp001 stopped",
		"cp001 rebooting", "cp001 stuck",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}

	stop(t, srv)

	if got := states(t, srv); len(got) != none {
		t.Errorf("after the stop: got %q, want none", got)
	}
}

func TestStart_invalidProfile(t *testing.T) {
	t.Parallel()

	client, _, _ := connect(t)
	prof := testProfile()
	prof.Evses = none

	_, err := client.StartStation(t.Context(), &vevseapi.StartStationRequest{
		Profile: prof, Demand: testDemand(), Relay: false,
	})
	if codeOf(err) != codes.InvalidArgument {
		t.Errorf("got %v, want InvalidArgument", err)
	}
}

// actionCalls returns one call per EVSE action, by name.
func actionCalls(
	ctx context.Context,
	client vevseapi.StationServiceClient,
) map[string]func(int32) error {
	return map[string]func(int32) error{
		plugInCall: func(evse int32) error {
			_, err := client.PlugIn(ctx, &vevseapi.PlugInRequest{
				StationId: stationID, Evse: evse,
			})

			return err //nolint:wrapcheck // the test reads the status
		},
		unplugCall: func(evse int32) error {
			_, err := client.Unplug(ctx, &vevseapi.UnplugRequest{
				StationId: stationID, Evse: evse,
			})

			return err //nolint:wrapcheck // the test reads the status
		},
		demandCall: func(evse int32) error {
			_, err := client.SetDemand(ctx, &vevseapi.SetDemandRequest{
				StationId: stationID, Evse: evse, Demand: testDemand(),
			})

			return err //nolint:wrapcheck // the test reads the status
		},
		"pause": func(evse int32) error {
			_, err := client.Pause(ctx, &vevseapi.PauseRequest{
				StationId: stationID, Evse: evse,
			})

			return err //nolint:wrapcheck // the test reads the status
		},
		"resume": func(evse int32) error {
			_, err := client.Resume(ctx, &vevseapi.ResumeRequest{
				StationId: stationID, Evse: evse,
			})

			return err //nolint:wrapcheck // the test reads the status
		},
		"car fault": func(evse int32) error {
			_, err := client.CarFault(ctx, &vevseapi.CarFaultRequest{
				StationId: stationID, Evse: evse,
			})

			return err //nolint:wrapcheck // the test reads the status
		},
		"fault": func(evse int32) error {
			_, err := client.RaiseFault(ctx, &vevseapi.RaiseFaultRequest{
				StationId: stationID, Evse: evse, Fault: "tilt",
			})

			return err //nolint:wrapcheck // the test reads the status
		},
		"token": func(evse int32) error {
			_, err := client.PresentToken(ctx, &vevseapi.PresentTokenRequest{
				StationId: stationID, Evse: evse,
				Token: &vevseapi.Token{Value: cardUID, Type: "ISO14443"},
			})

			return err //nolint:wrapcheck // the test reads the status
		},
	}
}

func TestNetwork(t *testing.T) {
	t.Parallel()

	for relay, want := range map[bool]codes.Code{
		true: codes.OK, false: codes.FailedPrecondition,
	} {
		client, _, _ := connect(t)

		_, err := client.StartStation(t.Context(),
			&vevseapi.StartStationRequest{
				Profile: testProfile(), Demand: testDemand(), Relay: relay,
			})
		if err != nil {
			t.Fatal(err)
		}

		_, err = client.NetworkDown(t.Context(),
			&vevseapi.NetworkDownRequest{StationId: stationID})
		if codeOf(err) != want {
			t.Errorf("relay %t: down: got %v, want %v", relay, err, want)
		}

		_, err = client.NetworkUp(t.Context(),
			&vevseapi.NetworkUpRequest{StationId: stationID})
		if codeOf(err) != want {
			t.Errorf("relay %t: up: got %v, want %v", relay, err, want)
		}
	}
}

// wantPayloads returns what each action sends to EVerest.
func wantPayloads(t *testing.T) map[string]string {
	t.Helper()

	demand := carsim.Demand{CurrentA: carCurrentA, Phases: threePhases}

	plugIn, err := carsim.PlugIn(evse1, demand)
	if err != nil {
		t.Fatal(err)
	}

	draw, err := carsim.SetDemand(evse1, demand)
	if err != nil {
		t.Fatal(err)
	}

	return map[string]string{
		plugInCall:  plugIn.Payload,
		unplugCall:  carsim.Unplug(evse1).Payload,
		demandCall:  draw.Payload,
		"pause":     carsim.Pause(evse1).Payload,
		"resume":    draw.Payload,
		"car fault": carsim.Fault(evse1).Payload,
		"token":     cardUID,
		"fault":     `{"raise":"true","error_type":"TiltDetected"}`,
	}
}

// lastPayload returns what the station published last.
func lastPayload(stations *testutil.Stations) string {
	published := stations.Bus(stationID).Published()

	return string(published[len(published)-one].Payload)
}

func wantInvalid(t *testing.T, name string, err error) {
	t.Helper()

	if codeOf(err) != codes.InvalidArgument {
		t.Errorf("%s: got %v, want InvalidArgument", name, err)
	}
}

func TestActions(t *testing.T) {
	t.Parallel()

	client, stations, _ := connect(t)
	start(t, client)

	calls := actionCalls(t.Context(), client)
	payloads := wantPayloads(t)

	for name, call := range calls {
		// A demand without a car sends nothing.
		err := errors.Join(calls[plugInCall](evse1), call(evse1))
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}

		got := lastPayload(stations)
		if !strings.Contains(got, payloads[name]) {
			t.Errorf("%s: sent %s, want %s", name, got, payloads[name])
		}

		err = call(noSuchEVSE)
		wantInvalid(t, name, err)
	}

	want := len(calls) + len(calls)
	if got := len(stations.Bus(stationID).Published()); got != want {
		t.Errorf("published %d messages, want %d", got, want)
	}
}

func TestActions_unknownStation(t *testing.T) {
	t.Parallel()

	client, _, _ := connect(t)

	_, err := client.PlugIn(t.Context(), &vevseapi.PlugInRequest{
		StationId: "nope", Evse: evse1,
	})
	if codeOf(err) != codes.NotFound {
		t.Errorf("got %v, want NotFound", err)
	}

	stream, err := client.WatchEvents(t.Context(),
		&vevseapi.WatchEventsRequest{StationId: "nope"})
	if err == nil {
		_, err = stream.Recv()
	}

	if codeOf(err) != codes.NotFound {
		t.Errorf("WatchEvents: got %v, want NotFound", err)
	}
}

// awaitEvent pushes one TransactionStarted event and returns what the stream
// delivers. The header says that the server listens, so one is enough.
func awaitEvent(
	t *testing.T,
	stream vevseapi.StationService_WatchEventsClient,
	bus *testutil.Bus,
) *vevseapi.WatchEventsResponse {
	t.Helper()

	_, err := stream.Header()
	if err != nil {
		t.Fatal(err)
	}

	bus.Push(testutil.EventsFilter,
		testutil.Event(evse1, station.TransactionStarted, sessionID))

	event, err := stream.Recv()
	if err != nil {
		t.Fatal(err)
	}

	return event
}

func TestWatchEvents(t *testing.T) {
	t.Parallel()

	client, stations, srv := connect(t)
	start(t, client)

	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()

	stream, err := client.WatchEvents(ctx,
		&vevseapi.WatchEventsRequest{StationId: stationID})
	if err != nil {
		t.Fatal(err)
	}

	got := awaitEvent(t, stream, stations.Bus(stationID))

	if got.GetName() != string(station.TransactionStarted) ||
		got.GetEvse() != evse1 || got.GetSessionId() != sessionID ||
		got.GetTime() == nil {
		t.Errorf("got %v", got)
	}

	err = srv.StopAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	_, err = stream.Recv()
	if !errors.Is(err, io.EOF) {
		t.Errorf("after StopAll: got %v, want the end of the stream", err)
	}
}

// remote is a station whose answers come from another gRPC server.
type remote struct {
	server.Station

	err  error
	stop error // the answer to Stop
}

func (*remote) Start(context.Context) error { return nil }

func (r *remote) Stop(context.Context) error { return r.stop }

func (r *remote) PlugIn(int) error { return r.err }

func (r *remote) Reboot(context.Context) error { return r.err }

// remoteServer returns a server with one started [remote] station.
func remoteServer(t *testing.T, failure, stopFailure error) *server.Server {
	t.Helper()

	srv, err := server.New(server.Config{NewStation: func(
		server.Setup,
	) (server.Station, error) {
		return &remote{
			Station: nil, err: failure, stop: stopFailure,
		}, nil
	}, Machine: nil})
	if err != nil {
		t.Fatal(err)
	}

	_, err = srv.StartStation(t.Context(), &vevseapi.StartStationRequest{
		Profile: testProfile(), Demand: testDemand(), Relay: false,
	})
	if err != nil {
		t.Fatal(err)
	}

	return srv
}

func TestServer_keepsTheStatusOfARemoteStation(t *testing.T) {
	t.Parallel()

	failure := status.Error(codes.InvalidArgument, "no such EVSE")
	srv := remoteServer(t, failure, failure)

	_, err := srv.PlugIn(t.Context(), &vevseapi.PlugInRequest{
		StationId: stationID, Evse: evse1,
	})
	if status.Code(err) != codes.InvalidArgument ||
		status.Convert(err).Message() != "no such EVSE" {
		t.Errorf("PlugIn: got %v, want the status of the station", err)
	}

	err = srv.StopAll(t.Context())
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("StopAll: got %v, want InvalidArgument", err)
	}
}

func TestRebootStation(t *testing.T) {
	t.Parallel()

	client, stations, _ := connect(t)
	request := &vevseapi.RebootStationRequest{StationId: stationID}

	_, err := client.RebootStation(t.Context(), request)
	if codeOf(err) != codes.NotFound {
		t.Errorf("no station: got %v, want NotFound", err)
	}

	start(t, client)

	_, err = client.RebootStation(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}

	if got := len(stations.Runtime.Stopped()); got != one {
		t.Errorf("EVerest stopped %d times, want 1", got)
	}

	_, err = client.PlugIn(t.Context(), &vevseapi.PlugInRequest{
		StationId: stationID, Evse: evse1,
	})
	if err != nil {
		t.Errorf("PlugIn after the reboot: %v", err)
	}
}

func TestRebootStation_forgetsAStationThatDoesNotComeBack(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		code      codes.Code
		stop      error
		forgotten bool
	}{
		{codes.DeadlineExceeded, nil, true},
		{codes.DeadlineExceeded, station.ErrNotRunning, true},
		{codes.Aborted, nil, true},
		{codes.DeadlineExceeded, errStop, false}, // it may still run
		{codes.FailedPrecondition, nil, false},   // it did not run
	} {
		srv := remoteServer(t, status.Error(test.code, "reboot failed"),
			test.stop)

		_, err := srv.RebootStation(t.Context(),
			&vevseapi.RebootStationRequest{StationId: stationID})
		if status.Code(err) != test.code {
			t.Errorf("got %v, want %s", err, test.code)
		}

		_, err = srv.PlugIn(t.Context(), &vevseapi.PlugInRequest{
			StationId: stationID, Evse: evse1,
		})
		if (status.Code(err) == codes.NotFound) != test.forgotten {
			t.Errorf("%s: PlugIn: got %v, want forgotten %t", test.code,
				err, test.forgotten)
		}
	}
}

func TestWatchMessages(t *testing.T) {
	t.Parallel()

	client, stations, _ := connect(t)
	start(t, client)

	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()

	stream, err := client.WatchMessages(ctx,
		&vevseapi.WatchMessagesRequest{StationId: stationID})
	if err != nil {
		t.Fatal(err)
	}

	// The header comes before the first message.
	header, err := stream.Header()
	if err != nil || header == nil {
		t.Fatalf("header: got %v, %v", header, err)
	}

	err = stations.LogMessage(stationID, "boot1",
		"2026-12-21T12:00:00.5Z: ChargePoint>CentralSystem Heartbeat ",
		`[2, "h1", "Heartbeat", {}]`)
	if err != nil {
		t.Fatal(err)
	}

	got, err := stream.Recv()
	if err != nil {
		t.Fatal(err)
	}

	stamp := got.GetTime().AsTime().Format(time.RFC3339Nano)
	if !got.GetSent() || got.GetText() != `[2,"h1","Heartbeat",{}]` ||
		stamp != "2026-12-21T12:00:00.5Z" {
		t.Errorf("got %v", got)
	}
}

// slowStation is a station whose Start and Reboot wait, and whose Stop gives
// one result after the other.
type slowStation struct {
	server.Station

	starting chan struct{}
	start    chan struct{}
	stops    chan error

	rebooting chan struct{}
	reboot    chan struct{}

	hasEnded atomic.Bool
}

func (s *slowStation) HasEnded(context.Context) bool {
	return s.hasEnded.Load()
}

func (s *slowStation) Start(context.Context) error {
	close(s.starting)
	<-s.start

	return nil
}

func (s *slowStation) Stop(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err() //nolint:wrapcheck // a fake
	}

	return <-s.stops
}

func (s *slowStation) Reboot(context.Context) error {
	s.rebooting <- struct{}{}

	<-s.reboot

	return nil
}

// Messages brings the accepted BootNotification, for which a fleet waits.
func (*slowStation) Messages(
	ctx context.Context,
) (<-chan station.Message, error) {
	texts := []string{
		`[2,"b1","BootNotification",` +
			`{"chargePointModel":"m","chargePointVendor":"v"}]`,
		`[3,"b1",{"currentTime":"2026-12-25T00:00:00Z",` +
			`"interval":300,"status":"Accepted"}]`,
	}
	boot := make(chan station.Message, len(texts))

	for index, text := range texts {
		boot <- station.Message{
			Time: time.Time{}, Sent: index == first, Text: text,
		}
	}

	context.AfterFunc(ctx, func() { close(boot) })

	return boot, nil
}

func slowServer(t *testing.T, stops ...error) (*server.Server, *slowStation) {
	t.Helper()

	slow := &slowStation{
		Station: nil, starting: make(chan struct{}),
		start: make(chan struct{}), stops: make(chan error, len(stops)),
		rebooting: make(chan struct{}), reboot: make(chan struct{}),
		hasEnded: atomic.Bool{},
	}
	for _, err := range stops {
		slow.stops <- err
	}

	srv, err := server.New(server.Config{NewStation: func(
		server.Setup,
	) (server.Station, error) {
		return slow, nil
	}, Machine: nil})
	if err != nil {
		t.Fatal(err)
	}

	return srv, slow
}

func startRequest() *vevseapi.StartStationRequest {
	return &vevseapi.StartStationRequest{
		Profile: testProfile(), Demand: testDemand(), Relay: false,
	}
}

// StopAll leaves a station that still starts to its start, which stops it.
func TestStartStation_stoppedWhileItStarts(t *testing.T) {
	t.Parallel()

	srv, slow := slowServer(t, nil)
	started := make(chan error, one)

	go func() {
		_, err := srv.StartStation(t.Context(), startRequest())
		started <- err
	}()

	<-slow.starting

	err := srv.StopAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	close(slow.start)

	err = <-started
	if codeOf(err) != codes.Aborted {
		t.Errorf("got %v, want Aborted", err)
	}

	if len(slow.stops) != none {
		t.Error("the station that started late still runs")
	}
}

// When the start cannot stop it, the client still can.
func TestStartStation_stoppedWhileItStartsAgain(t *testing.T) {
	t.Parallel()

	srv, slow := slowServer(t, errStop, nil)
	started := make(chan error, one)

	go func() {
		_, err := srv.StartStation(t.Context(), startRequest())
		started <- err
	}()

	<-slow.starting

	err := srv.StopAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	close(slow.start)

	err = <-started
	if codeOf(err) != codes.Aborted ||
		!strings.Contains(err.Error(), errStop.Error()) {
		t.Errorf("got %v, want Aborted with the reason", err)
	}

	got := []codes.Code{stop(t, srv), stop(t, srv)}
	if !slices.Equal(got, []codes.Code{codes.OK, codes.NotFound}) {
		t.Errorf("stop: got %v, want OK, NotFound", got)
	}
}

// A station does not run while it reboots. The server must not forget it.
func TestStopStation_whileItReboots(t *testing.T) {
	t.Parallel()

	srv, slow := slowServer(t, station.ErrNotRunning, nil)
	close(slow.start)

	_, err := srv.StartStation(t.Context(), startRequest())
	if err != nil {
		t.Fatal(err)
	}

	rebooted := make(chan error, one)

	go func() {
		_, err := srv.RebootStation(t.Context(),
			&vevseapi.RebootStationRequest{StationId: stationID})
		rebooted <- err
	}()

	<-slow.rebooting

	during := stop(t, srv)

	slow.reboot <- struct{}{}

	err = <-rebooted
	if err != nil {
		t.Errorf("reboot: %v", err)
	}

	got := []codes.Code{during, stop(t, srv)}
	if !slices.Equal(got, []codes.Code{codes.FailedPrecondition, codes.OK}) {
		t.Errorf("got %v, want FailedPrecondition, OK", got)
	}
}

// A station can end by itself and not come back. A stop makes the server
// forget it, so that a client can start it again.
func TestStopStation_endedByItself(t *testing.T) {
	t.Parallel()

	srv, slow := slowServer(t, station.ErrNotRunning, nil)
	close(slow.start)

	_, err := srv.StartStation(t.Context(), startRequest())
	if err != nil {
		t.Fatal(err)
	}

	got := []codes.Code{stop(t, srv), stop(t, srv)}
	if !slices.Equal(got, []codes.Code{codes.OK, codes.NotFound}) {
		t.Errorf("got %v, want OK, NotFound", got)
	}
}

// StopAll leaves a station that reboots to its reboot, which stops it.
func TestRebootStation_stoppedWhileItReboots(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		stops []error
		left  codes.Code // the answer to StopStation afterwards
	}{
		"stops":         {[]error{nil}, codes.NotFound},
		"does not stop": {[]error{errStop, nil}, codes.OK},
	} {
		srv, slow := slowServer(t, test.stops...)
		close(slow.start)

		_, err := srv.StartStation(t.Context(), startRequest())
		if err != nil {
			t.Fatal(err)
		}

		stopDuringReboot(t, srv, slow, func() error {
			_, err := srv.RebootStation(t.Context(),
				&vevseapi.RebootStationRequest{StationId: stationID})

			return err //nolint:wrapcheck // the test looks at the status
		})

		if got := stop(t, srv); got != test.left {
			t.Errorf("%s: stop afterwards: got %v, want %v", name, got,
				test.left)
		}
	}
}

// The same holds for a reboot that comes from the fleet.
func TestDoAction_stoppedWhileItReboots(t *testing.T) {
	t.Parallel()

	srv, slow := slowServer(t, nil)
	close(slow.start)

	plan := fleetPlan()
	plan.Count, plan.Script, plan.Sessions = one, "", none

	_, err := srv.StartFleet(t.Context(), plan)
	if err != nil {
		t.Fatal(err)
	}

	stopDuringReboot(t, srv, slow, func() error {
		for {
			_, err := srv.DoAction(t.Context(), &vevseapi.DoActionRequest{
				StationIds: []string{stationID}, Action: "reboot",
			})
			if codeOf(err) != codes.FailedPrecondition {
				return err //nolint:wrapcheck // the test looks at the status
			}

			time.Sleep(pushEvery) // the station is not up yet
		}
	})

	if got := stop(t, srv); got != codes.NotFound {
		t.Errorf("stop afterwards: got %v, want NotFound", got)
	}
}

// stopDuringReboot calls StopAll while reboot runs, which then has to end
// with Aborted.
func stopDuringReboot(
	t *testing.T, srv *server.Server, slow *slowStation, reboot func() error,
) {
	t.Helper()

	rebooted := make(chan error, one)

	go func() { rebooted <- reboot() }()

	<-slow.rebooting

	err := srv.StopAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	slow.reboot <- struct{}{}

	err = <-rebooted
	if codeOf(err) != codes.Aborted {
		t.Errorf("reboot: got %v, want Aborted", err)
	}
}

// A station can be of a type that Go cannot compare.
func TestStopStation_notComparable(t *testing.T) {
	t.Parallel()

	_, slow := slowServer(t, nil)
	close(slow.start)

	srv, err := server.New(server.Config{NewStation: func(
		server.Setup,
	) (server.Station, error) {
		return listStation{Station: slow, list: nil}, nil
	}, Machine: nil})
	if err != nil {
		t.Fatal(err)
	}

	_, err = srv.StartStation(t.Context(), startRequest())
	if err != nil {
		t.Fatal(err)
	}

	if got := stop(t, srv); got != codes.OK {
		t.Errorf("got %v, want OK", got)
	}
}

type listStation struct {
	server.Station

	list []int
}

// A client can try again after a stop that failed.
func TestStopStation_again(t *testing.T) {
	t.Parallel()

	for name, second := range map[string]error{
		"stops now":         nil,
		"had stopped after": station.ErrNotRunning,
	} {
		srv, slow := slowServer(t, errStop, second)
		close(slow.start)

		_, err := srv.StartStation(t.Context(), startRequest())
		if err != nil {
			t.Fatal(err)
		}

		got := []codes.Code{stop(t, srv), stop(t, srv), stop(t, srv)}
		want := []codes.Code{codes.Internal, codes.OK, codes.NotFound}

		if !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
}

// stop stops the station and returns the code of the answer.
func stop(t *testing.T, srv *server.Server) codes.Code {
	t.Helper()

	_, err := srv.StopStation(t.Context(),
		&vevseapi.StopStationRequest{StationId: stationID})

	return codeOf(err)
}
