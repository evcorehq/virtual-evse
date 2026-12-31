//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package remote_test

import (
	"context"
	"errors"
	"math"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/internal/remote"
	"github.com/evcorehq/virtual-evse/internal/testutil"
	"github.com/evcorehq/virtual-evse/server"
	"github.com/evcorehq/virtual-evse/station"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// The tests drive a station of a real server in memory (bufconn), whose
// EVerest is replaced by the fakes of internal/testutil.

const (
	stationID   = "cp001"
	evse1       = 1
	noSuchEVSE  = 2
	bufferSize  = 1 << 20
	waitLimit   = 5 * time.Second
	maxCurrentA = 32
	carCurrentA = 16
	cardUID     = "AABBCCDD"
	one         = 1
	zero        = 0
)

func demand() carsim.Demand {
	return carsim.Demand{CurrentA: carCurrentA, Phases: carsim.ThreePhases}
}

// startRemote starts a station on a server in memory.
func startRemote(t *testing.T) (*remote.Station, *testutil.Stations) {
	t.Helper()

	client, stations := serve(t)

	//nolint:exhaustruct_v5 // no security
	_, err := client.StartStation(t.Context(), &vevseapi.StartStationRequest{
		Profile: &vevseapi.Profile{
			OcppVersion: "1.6", StationId: stationID,
			CsmsUrl: "ws://localhost:8180/", Evses: evse1,
			ConnectorType: "cType2", MaxCurrentA: maxCurrentA,
			Vendor: "evcore", Model: "virtual-evse", FirmwareVersion: "0.1",
		},
		Demand: remote.DemandOf(demand()),
	})
	if err != nil {
		t.Fatal(err)
	}

	return remote.New(stationID,
		func() (vevseapi.StationServiceClient, error) {
			return client, nil
		}), stations
}

// serve serves fake stations and returns a client of the server.
//
//nolint:ireturn // the generated client is an interface
func serve(
	t *testing.T,
) (vevseapi.StationServiceClient, *testutil.Stations) {
	t.Helper()

	stations := testutil.NewStations(t.TempDir())

	srv, err := server.New(server.Config{
		NewStation: stations.New, Machine: nil,
	})
	if err != nil {
		t.Fatal(err)
	}

	listener := bufconn.Listen(bufferSize)
	grpcServer := grpc.NewServer()
	vevseapi.RegisterStationServiceServer(grpcServer, srv)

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

	return vevseapi.NewStationServiceClient(conn), stations
}

func actions(vevse *remote.Station) map[string]func(evse int) error {
	return map[string]func(evse int) error{
		"plug in": vevse.PlugIn,
		"demand": func(evse int) error {
			return vevse.SetDemand(evse, demand())
		},
		"pause":     vevse.Pause,
		"resume":    vevse.Resume,
		"car fault": vevse.CarFault,
		"token": func(evse int) error {
			return vevse.PresentToken(evse, station.Token{
				Value: cardUID, Type: station.TokenISO14443,
			})
		},
		"unplug": vevse.Unplug,
	}
}

// TestNetwork checks that the error of the server arrives: the station has
// no relay.
func TestNetwork(t *testing.T) {
	t.Parallel()

	vevse, _ := startRemote(t)

	for name, call := range map[string]func() error{
		"down": vevse.NetworkDown, "up": vevse.NetworkUp,
	} {
		err := call()
		if status.Code(err) != codes.FailedPrecondition {
			t.Errorf("%s: got %v, want FailedPrecondition", name, err)
		}
	}
}

// wantPayloads returns what each action sends to EVerest.
func wantPayloads(t *testing.T) map[string]string {
	t.Helper()

	plugIn, err := carsim.PlugIn(evse1, demand())
	if err != nil {
		t.Fatal(err)
	}

	draw, err := carsim.SetDemand(evse1, demand())
	if err != nil {
		t.Fatal(err)
	}

	return map[string]string{
		"plug in":   plugIn.Payload,
		"demand":    draw.Payload,
		"pause":     carsim.Pause(evse1).Payload,
		"resume":    draw.Payload,
		"car fault": carsim.Fault(evse1).Payload,
		"token":     cardUID,
		"unplug":    carsim.Unplug(evse1).Payload,
	}
}

// lastPayload returns what the station published last.
func lastPayload(stations *testutil.Stations) string {
	published := stations.Bus(stationID).Published()

	return string(published[len(published)-one].Payload)
}

func wantInvalid(t *testing.T, name string, err error) {
	t.Helper()

	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("%s: got %v, want InvalidArgument", name, err)
	}
}

func TestActions(t *testing.T) {
	t.Parallel()

	vevse, stations := startRemote(t)
	calls := actions(vevse)
	payloads := wantPayloads(t)

	for name, call := range calls {
		// A demand without a car sends nothing.
		err := errors.Join(vevse.PlugIn(evse1), call(evse1))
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

func TestClientError(t *testing.T) {
	t.Parallel()

	vevse := remote.New(stationID,
		func() (vevseapi.StationServiceClient, error) {
			return nil, station.ErrNotRunning
		})

	calls := actions(vevse)
	calls["reboot"] = func(int) error { return vevse.Reboot(t.Context()) }
	calls["events"] = func(int) error {
		_, err := vevse.Events(t.Context())

		return err //nolint:wrapcheck // the test reads it
	}
	calls["messages"] = func(int) error {
		_, err := vevse.Messages(t.Context())

		return err //nolint:wrapcheck // the test reads it
	}

	for name, call := range calls {
		err := call(evse1)
		if !errors.Is(err, station.ErrNotRunning) {
			t.Errorf("%s: got %v, want ErrNotRunning", name, err)
		}
	}
}

// The server refuses a stream of a station that it does not have.
func TestStreams_noStation(t *testing.T) {
	t.Parallel()

	client, _ := serve(t)
	vevse := remote.New("nobody",
		func() (vevseapi.StationServiceClient, error) { return client, nil })

	_, err := vevse.Events(t.Context())
	if status.Code(err) != codes.NotFound {
		t.Errorf("Events: got %v, want NotFound", err)
	}

	_, err = vevse.Messages(t.Context())
	if status.Code(err) != codes.NotFound {
		t.Errorf("Messages: got %v, want NotFound", err)
	}
}

func TestEvents(t *testing.T) {
	t.Parallel()

	vevse, stations := startRemote(t)

	events, err := vevse.Events(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	// Events returns once the server listens, so one event is enough.
	stations.Bus(stationID).Push(testutil.EventsFilter,
		testutil.Event(evse1, station.TransactionStarted, "session-1"))

	select {
	case got := <-events:
		if got.EVSE != evse1 || got.Name != station.TransactionStarted ||
			got.SessionID != "session-1" || got.Time.IsZero() {
			t.Errorf("got %+v", got)
		}
	case <-time.After(waitLimit):
		t.Fatal("no event")
	}
}

func TestMessages_goOnAfterAReboot(t *testing.T) {
	t.Parallel()

	vevse, stations := startRemote(t)

	messages, err := vevse.Messages(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	for _, boot := range []string{"boot1", "boot2"} {
		err = stations.LogMessage(stationID, boot,
			"2026-12-21T12:00:00.5Z: ChargePoint>CentralSystem Heartbeat ",
			`[2, "`+boot+`", "Heartbeat", {}]`)
		if err != nil {
			t.Fatal(err)
		}

		awaitMessage(t, messages, boot)

		err = vevse.Reboot(t.Context())
		if err != nil {
			t.Fatal(err)
		}
	}
}

// awaitMessage checks the next message, which holds text.
func awaitMessage(
	t *testing.T,
	messages <-chan station.Message,
	text string,
) {
	t.Helper()

	select {
	case got := <-messages:
		if !got.Sent || got.Time.IsZero() || !strings.Contains(got.Text, text) {
			t.Errorf("got %+v, want %s", got, text)
		}
	case <-time.After(waitLimit):
		t.Fatal("no message")
	}
}

// listClient answers ListStations only.
type listClient struct {
	vevseapi.StationServiceClient

	state string
	err   error
}

func (c listClient) ListStations(
	context.Context, *vevseapi.ListStationsRequest, ...grpc.CallOption,
) (*vevseapi.ListStationsResponse, error) {
	//nolint:exhaustruct_v5 // the state is enough
	return &vevseapi.ListStationsResponse{Stations: []*vevseapi.StationInfo{
		{StationId: stationID, State: c.state},
	}}, c.err
}

func TestHasEnded(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		state string
		err   error
		want  bool
	}{
		"ended":     {"stopped", nil, true},
		"runs":      {"running", nil, false},
		"no answer": {"stopped", errNoAnswer, false},
	} {
		vevse := remote.New(stationID,
			func() (vevseapi.StationServiceClient, error) {
				return listClient{
					StationServiceClient: nil,
					state:                test.state, err: test.err,
				}, nil
			})
		if got := vevse.HasEnded(t.Context()); got != test.want {
			t.Errorf("%s: got %t, want %t", name, got, test.want)
		}
	}
}

var errNoAnswer = errors.New("no answer")

// A rate that the message cannot carry must not become no limit.
func TestDegradeNetwork_invalid(t *testing.T) {
	t.Parallel()

	vevse, _ := startRemote(t)

	tooFast := math.MaxInt32
	tooFast++ // negative where int has 32 bits, which is not valid either

	for _, rate := range []int{-one, tooFast} {
		err := vevse.DegradeNetwork(station.Network{
			Delay: time.Second, BytesPerSecond: rate, BreakEvery: zero,
			IsSilent: false,
		})
		if !errors.Is(err, station.ErrInvalidNetwork) {
			t.Errorf("rate %d: got %v, want ErrInvalidNetwork", rate, err)
		}
	}
}
