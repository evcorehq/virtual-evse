//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package server_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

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
)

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
		Vendor:            "evcore",
		Model:             "virtual-evse",
		FirmwareVersion:   "0.1",
		MeterInterval:     nil,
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
		"plug in": func(evse int32) error {
			_, err := client.PlugIn(ctx, &vevseapi.PlugInRequest{
				StationId: stationID, Evse: evse,
			})

			return err //nolint:wrapcheck // the test reads the status
		},
		"unplug": func(evse int32) error {
			_, err := client.Unplug(ctx, &vevseapi.UnplugRequest{
				StationId: stationID, Evse: evse,
			})

			return err //nolint:wrapcheck // the test reads the status
		},
		"demand": func(evse int32) error {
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

func TestActions(t *testing.T) {
	t.Parallel()

	client, stations, _ := connect(t)
	start(t, client)

	calls := actionCalls(t.Context(), client)

	for name, call := range calls {
		// A demand without a car sends nothing.
		err := errors.Join(calls["plug in"](evse1), call(evse1))
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}

		err = call(noSuchEVSE)
		if codeOf(err) != codes.InvalidArgument {
			t.Errorf("%s at EVSE 3: got %v, want InvalidArgument", name, err)
		}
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

// awaitEvent pushes a TransactionStarted event until the stream delivers
// it: the server subscribes only once the stream has started.
func awaitEvent(
	t *testing.T,
	stream vevseapi.StationService_WatchEventsClient,
	bus *testutil.Bus,
) *vevseapi.WatchEventsResponse {
	t.Helper()

	received := make(chan *vevseapi.WatchEventsResponse, one)

	go func() {
		event, err := stream.Recv()
		if err == nil {
			received <- event
		}
	}()

	deadline := time.After(waitLimit)

	for {
		bus.Push(testutil.EventsFilter,
			testutil.Event(evse1, station.TransactionStarted, sessionID))

		select {
		case got := <-received:
			return got
		case <-time.After(pushEvery):
		case <-deadline:
			t.Fatal("no event")

			return nil
		}
	}
}

func TestWatchEvents(t *testing.T) {
	t.Parallel()

	client, stations, srv := connect(t)
	start(t, client)

	stream, err := client.WatchEvents(t.Context(),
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

	// StopAll ends the stream.
	err = srv.StopAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}
}

// remote is a station whose answers come from another gRPC server.
type remote struct {
	server.Station

	err error
}

func (*remote) Start(context.Context) error { return nil }

func (r *remote) Stop(context.Context) error { return r.err }

func (r *remote) PlugIn(int) error { return r.err }

func (r *remote) Reboot(context.Context) error { return r.err }

// remoteServer returns a server with one started [remote] station.
func remoteServer(t *testing.T, failure error) *server.Server {
	t.Helper()

	srv, err := server.New(server.Config{NewStation: func(
		server.Setup,
	) (server.Station, error) {
		return &remote{Station: nil, err: failure}, nil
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

	srv := remoteServer(t, status.Error(codes.InvalidArgument, "no such EVSE"))

	_, err := srv.PlugIn(t.Context(), &vevseapi.PlugInRequest{
		StationId: stationID, Evse: evse1,
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("PlugIn: got %v, want InvalidArgument", err)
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

	for code, forgotten := range map[codes.Code]bool{
		codes.DeadlineExceeded:   true,
		codes.FailedPrecondition: false, // it did not run
	} {
		srv := remoteServer(t, status.Error(code, "reboot failed"))

		_, err := srv.RebootStation(t.Context(),
			&vevseapi.RebootStationRequest{StationId: stationID})
		if status.Code(err) != code {
			t.Errorf("got %v, want %s", err, code)
		}

		_, err = srv.PlugIn(t.Context(), &vevseapi.PlugInRequest{
			StationId: stationID, Evse: evse1,
		})
		if (status.Code(err) == codes.NotFound) != forgotten {
			t.Errorf("%s: PlugIn: got %v, want forgotten %t", code, err,
				forgotten)
		}
	}
}

func TestWatchMessages(t *testing.T) {
	t.Parallel()

	client, stations, _ := connect(t)
	start(t, client)

	err := stations.LogMessage(stationID, "boot1",
		"2026-12-21T12:00:00.5Z: ChargePoint>CentralSystem Heartbeat ",
		`[2, "h1", "Heartbeat", {}]`)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()

	stream, err := client.WatchMessages(ctx,
		&vevseapi.WatchMessagesRequest{StationId: stationID})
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
