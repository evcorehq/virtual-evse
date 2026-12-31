//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package tui

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/evcorehq/virtual-evse/script"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	waitLimit = 5 * time.Second

	firstID  = "cp001"
	secondID = "cp002"
	newID    = "cp009"
	plugIn   = "plug-in"
	isUp     = "running"

	showsAABB = "token AABB ISO14443"
)

// server is a hand-written vevse serve. It has no fleet until StartFleet,
// and passes on what it was asked.
type server struct {
	vevseapi.UnimplementedFleetServiceServer
	vevseapi.UnimplementedStationServiceServer

	hasFleet bool
	// started tells one fleet from another.
	started *timestamppb.Timestamp
	// singles are the stations outside the fleet.
	singles []*vevseapi.StationInfo
	// listErr is the answer to ListStations, or nil.
	listErr error

	// fault is the one that cp009 has.
	fault string

	mu    sync.Mutex // actions on several stations come together
	asked []string
}

func (s *server) ListStations(
	context.Context, *vevseapi.ListStationsRequest,
) (*vevseapi.ListStationsResponse, error) {
	return &vevseapi.ListStationsResponse{Stations: s.singles}, s.listErr
}

func (s *server) RaiseFault(
	_ context.Context, req *vevseapi.RaiseFaultRequest,
) (*vevseapi.RaiseFaultResponse, error) {
	s.fault = req.GetFault()

	return &vevseapi.RaiseFaultResponse{}, nil
}

func (s *server) ListFaults(
	context.Context, *vevseapi.ListFaultsRequest,
) (*vevseapi.ListFaultsResponse, error) {
	if s.fault == "" {
		return &vevseapi.ListFaultsResponse{}, nil
	}

	return &vevseapi.ListFaultsResponse{Faults: []*vevseapi.ActiveFault{
		{Evse: firstEVSE, Fault: s.fault},
	}}, nil
}

func (s *server) StartStation(
	_ context.Context, req *vevseapi.StartStationRequest,
) (*vevseapi.StartStationResponse, error) {
	stationID := req.GetProfile().GetStationId()
	s.singles = append(s.singles, &vevseapi.StationInfo{
		StationId: stationID, State: isUp, OcppVersion: "2.1", Evses: 2,
	})
	s.note("start " + stationID)

	return &vevseapi.StartStationResponse{}, nil
}

func (s *server) StopStation(
	_ context.Context, req *vevseapi.StopStationRequest,
) (*vevseapi.StopStationResponse, error) {
	s.singles = nil
	s.note("stop " + req.GetStationId())

	return &vevseapi.StopStationResponse{}, nil
}

func (s *server) PlugIn(
	_ context.Context, req *vevseapi.PlugInRequest,
) (*vevseapi.PlugInResponse, error) {
	s.note(fmt.Sprintf("plug-in %s %d", req.GetStationId(), req.GetEvse()))

	return &vevseapi.PlugInResponse{}, nil
}

func (*server) Unplug(
	context.Context, *vevseapi.UnplugRequest,
) (*vevseapi.UnplugResponse, error) {
	//nolint:wrapcheck // the fake is the server
	return nil, status.Error(codes.InvalidArgument, "no such EVSE")
}

func (s *server) PresentToken(
	_ context.Context, req *vevseapi.PresentTokenRequest,
) (*vevseapi.PresentTokenResponse, error) {
	s.note("token " + req.GetToken().GetValue() + " " +
		req.GetToken().GetType())

	return &vevseapi.PresentTokenResponse{}, nil
}

func (*server) WatchEvents(
	_ *vevseapi.WatchEventsRequest,
	stream grpc.ServerStreamingServer[vevseapi.WatchEventsResponse],
) error {
	err := stream.Send(&vevseapi.WatchEventsResponse{
		Evse: 2, Name: "SessionStarted", SessionId: "s-1",
		Time: timestamppb.Now(),
	})
	if err != nil {
		return err //nolint:wrapcheck // a gRPC status
	}

	<-stream.Context().Done()

	return nil
}

func (*server) GetMachine(
	context.Context, *vevseapi.GetMachineRequest,
) (*vevseapi.GetMachineResponse, error) {
	return &vevseapi.GetMachineResponse{
		Machine: &vevseapi.Machine{Cpus: 4}, SafeStations: 7,
	}, nil
}

func (s *server) GetFleet(
	context.Context, *vevseapi.GetFleetRequest,
) (*vevseapi.GetFleetResponse, error) {
	if !s.hasFleet {
		//nolint:wrapcheck // the fake is the server
		return nil, status.Error(
			codes.NotFound,
			"no fleet runs",
		)
	}

	return &vevseapi.GetFleetResponse{Fleet: &vevseapi.Fleet{
		Started: s.started, Speed: 1, Stations: []*vevseapi.FleetStation{
			{StationId: firstID, State: "idle"},
			{StationId: secondID, State: "idle"},
		},
	}}, nil
}

func (s *server) StartFleet(
	_ context.Context, req *vevseapi.StartFleetRequest,
) (*vevseapi.StartFleetResponse, error) {
	s.hasFleet = true
	s.note("start " + req.GetScript())

	return &vevseapi.StartFleetResponse{}, nil
}

func (s *server) DoAction(
	_ context.Context, req *vevseapi.DoActionRequest,
) (*vevseapi.DoActionResponse, error) {
	s.note(req.GetAction())
	s.note(req.GetStationIds()...)

	return &vevseapi.DoActionResponse{}, nil
}

func (s *server) SetFleetSpeed(
	context.Context, *vevseapi.SetFleetSpeedRequest,
) (*vevseapi.SetFleetSpeedResponse, error) {
	s.note("speed")

	return &vevseapi.SetFleetSpeedResponse{}, nil
}

func (s *server) StopFleet(
	context.Context, *vevseapi.StopFleetRequest,
) (*vevseapi.StopFleetResponse, error) {
	s.hasFleet = false
	s.note("stop")

	return &vevseapi.StopFleetResponse{}, nil
}

// WatchMessages sends a request and its answer, and ends for cp002.
func (*server) WatchMessages(
	req *vevseapi.WatchMessagesRequest,
	stream grpc.ServerStreamingServer[vevseapi.WatchMessagesResponse],
) error {
	if req.GetStationId() == secondID {
		//nolint:wrapcheck // the fake is the server
		return status.Error(
			codes.NotFound,
			"not up",
		)
	}

	for _, one := range []*vevseapi.WatchMessagesResponse{
		{Time: timestamppb.Now(), Sent: true, Text: `[2,"1","Heartbeat",{}]`},
		{Time: timestamppb.Now(), Text: `[4,"1","InternalError","",{}]`},
	} {
		err := stream.Send(one)
		if err != nil {
			return err //nolint:wrapcheck // a gRPC status
		}
	}

	<-stream.Context().Done()

	return nil
}

func (s *server) note(asked ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.asked = append(s.asked, asked...)
}

// serve returns a model that is connected to fake.
func serve(t *testing.T, fake *server) *Model {
	t.Helper()

	var config net.ListenConfig

	listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	grpcServer := grpc.NewServer()
	vevseapi.RegisterFleetServiceServer(grpcServer, fake)
	vevseapi.RegisterStationServiceServer(grpcServer, fake)

	go func() { _ = grpcServer.Serve(listener) }()

	conn, err := grpc.NewClient(listener.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = conn.Close()

		grpcServer.Stop()
	})

	model := NewModel(t.Context(), testConfig(conn, listener.Addr().String()))
	model.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})

	return model
}

// testConfig has forms with few fields.
func testConfig(conn grpc.ClientConnInterface, address string) Config {
	return Config{
		Fleets:   vevseapi.NewFleetServiceClient(conn),
		Stations: vevseapi.NewStationServiceClient(conn),
		Server:   address,
		Fleet: Form[*vevseapi.StartFleetRequest]{
			Fields: []Field{{Label: "script", Hint: "", Value: plugIn}},
			Read: func(values []string) (*vevseapi.StartFleetRequest, error) {
				return &vevseapi.StartFleetRequest{Script: values[0]}, nil
			},
		},
		Station: Form[*vevseapi.StartStationRequest]{
			Fields: []Field{{Label: "profile", Hint: "", Value: newID}},
			Read: func(values []string) (*vevseapi.StartStationRequest, error) {
				return &vevseapi.StartStationRequest{
					Profile: &vevseapi.Profile{StationId: values[0]},
				}, nil
			},
		},
		Script: Form[Run]{
			Fields: []Field{{Label: EVSELabel}, {Label: "file"}},
			Read: func(values []string) (Run, error) {
				evse, _ := strconv.Atoi(values[0]) // the interface sets it
				steps, err := script.Parse(strings.NewReader(scriptText))

				return Run{
					Name: "a.txt", Steps: steps, EVSE: evse, Card: "",
					Speed: 1,
				}, err //nolint:wrapcheck // the test shows it
			},
		},
		Status:  func(*vevseapi.Fleet) string { return "the status" },
		Summary: func(*vevseapi.Fleet) string { return "the summary" },
	}
}

// finish runs a command and those that follow from it.
func finish(model *Model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}

	msg := cmd()

	if _, isWatch := msg.(watchMsg); isWatch {
		return // the messages of a station have no end
	}

	batch, isBatch := msg.(tea.BatchMsg)
	if !isBatch {
		_, next := model.Update(msg)
		finish(model, next)

		return
	}

	for _, each := range batch {
		finish(model, each)
	}
}

// typed presses keys, one letter each, or enter for a line end.
func typed(model *Model, keys string) {
	for _, letter := range keys {
		msg := tea.KeyPressMsg{Code: letter, Text: string(letter)}
		if letter == '\n' {
			msg = tea.KeyPressMsg{Code: tea.KeyEnter}
		}

		_, cmd := model.Update(msg)

		// The cursor of a field blinks for ever.
		if model.form == nil && !model.command.Focused() {
			finish(model, cmd)
		}
	}
}

func TestCalls(t *testing.T) {
	t.Parallel()

	fake := &server{}
	model := serve(t, fake)
	finish(model, model.look())

	typed(model, "n\n") // starts the fleet and looks at it
	typed(model, "p")
	typed(model, "auy") // all of them have no identity
	typed(model, "+")
	typed(model, "Sy")
	wantShown(t, model, "the summary")
	typed(model, "\n")

	want := []string{
		"start plug-in", plugIn, firstID, "unplug", "speed", "stop",
	}
	if !slices.Equal(fake.asked, want) {
		t.Errorf("server was asked %q, want %q", fake.asked, want)
	}

	if model.fleet != nil || model.notice.failed {
		t.Errorf("fleet %v, notice %+v", model.fleet, model.notice)
	}
}

const scriptText = "plug-in\ntoken AABB MacAddress\nunplug"

// A single station has an EVSE that the user chooses, and no card.
func TestCalls_single(t *testing.T) {
	t.Parallel()

	fake := &server{}
	model := serve(t, fake)
	finish(model, model.look())

	typed(model, "s\n")
	wantShown(t, model, newID, "running", "OCPP 2.1, no relay", "1 of 2")

	typed(model, "ep")
	wantShown(t, model, "2 of 2", "done: plug-in on cp009")

	typed(model, "t")
	wantShown(t, model, "token ")
	typed(model, "AABB\nt") // the second one shows the same card
	typed(model, "u")
	wantShown(t, model, "unplug on cp009: no such EVSE")
	typed(model, "dy")
	wantShown(t, model, "No station runs.")

	want := []string{
		"start cp009", "plug-in cp009 2", showsAABB,
		showsAABB, "stop cp009",
	}
	if !slices.Equal(fake.asked, want) {
		t.Errorf("server was asked %q, want %q", fake.asked, want)
	}
}

// An action on all stations goes to the fleet and to the others.
func TestCalls_fleetAndSingle(t *testing.T) {
	t.Parallel()

	fake := &server{hasFleet: true, singles: []*vevseapi.StationInfo{
		{StationId: firstID, InFleet: true},
		{StationId: newID, State: isUp, Evses: 1},
	}}
	model := serve(t, fake)
	finish(model, model.look())
	typed(model, "apy")

	slices.Sort(fake.asked) // they come at the same time

	want := []string{plugIn, "plug-in cp009 1"}
	if !slices.Equal(fake.asked, want) {
		t.Errorf("server was asked %q, want %q", fake.asked, want)
	}
}

// A card that the user types is for the single stations. Those of the fleet
// show their own.
func TestCalls_typedCard(t *testing.T) {
	t.Parallel()

	fake := &server{hasFleet: true, singles: []*vevseapi.StationInfo{
		{StationId: firstID, InFleet: true},
		{StationId: newID, State: isUp, Evses: 1},
	}}
	model := serve(t, fake)
	finish(model, model.look())
	typed(model, "atAABB\ny")

	slices.Sort(fake.asked) // the calls run at the same time

	want := []string{"token", showsAABB}
	if !slices.Equal(fake.asked, want) {
		t.Errorf("server was asked %q, want %q", fake.asked, want)
	}
}

// "Stop" shows the last card again, also one from the list of actions.
func TestCalls_lastCard(t *testing.T) {
	t.Parallel()

	fake := &server{singles: []*vevseapi.StationInfo{
		{StationId: newID, State: isUp, Evses: 1},
	}}
	model := serve(t, fake)
	finish(model, model.look())

	last := script.Step{Action: script.Token}
	other := script.Step{Action: script.Token, Token: "BBBB"}

	finish(model, model.act(script.Step{Action: script.Token, Token: "AABB"}))
	finish(model, model.actAll("another card", script.Script{other}))
	finish(model, model.actAll("stop", script.Script{last}))

	model.token = noStep()
	finish(model, model.actAll("both", script.Script{other, last}))

	const showsBBBB = "token BBBB ISO14443"

	want := []string{showsAABB, showsBBBB, showsBBBB, showsBBBB, showsBBBB}
	if !slices.Equal(fake.asked, want) {
		t.Errorf("server was asked %q, want %q", fake.asked, want)
	}
}

// The steps after a wait do not go to a fleet that replaced the one of the
// user.
func TestCalls_otherFleet(t *testing.T) {
	t.Parallel()

	fake := &server{hasFleet: true, started: timestamppb.Now()}
	model := serve(t, fake)
	finish(model, model.look())
	typed(model, "a")

	steps := script.Script{waitStep(t), script.Step{Action: script.PlugIn}}
	finish(model, model.doAll("wait", steps, model.target()))

	cmd := model.doAll("wait", steps, model.target())
	fake.started = timestamppb.New(time.Now().Add(time.Second))

	finish(model, cmd)

	if want := []string{plugIn}; !slices.Equal(fake.asked, want) {
		t.Errorf("server was asked %q, want %q", fake.asked, want)
	}

	if !model.notice.failed {
		t.Errorf("notice %q", model.notice.text)
	}
}

func waitStep(t *testing.T) script.Step {
	t.Helper()

	step, err := script.ParseStep("wait 1ms")
	if err != nil {
		t.Fatal(err)
	}

	return step
}

func TestScript(t *testing.T) {
	t.Parallel()

	fake := &server{singles: []*vevseapi.StationInfo{
		{StationId: newID, State: isUp, Evses: 2},
	}}
	model := serve(t, fake)
	finish(model, model.look())
	typed(model, "eR\n")

	want := []string{"plug-in cp009 2", "token AABB MacAddress"}
	if !slices.Equal(fake.asked, want) {
		t.Errorf("server was asked %q, want %q", fake.asked, want)
	}

	wantShown(t, model, "a.txt on cp009, line 3, unplug: no such EVSE")

	if len(model.runs) != none {
		t.Errorf("still runs %v", model.runs)
	}
}

func TestMachine(t *testing.T) {
	t.Parallel()

	model := serve(t, &server{hasFleet: true})
	finish(model, model.look())
	typed(model, "m")
	wantShown(t, model, "This machine can take 7 stations now.", "4 CPUs")
}

func TestFollow_session(t *testing.T) {
	t.Parallel()

	model := serve(t, &server{hasFleet: true})
	finish(model, model.look())
	model.toggleSession()
	model.watched = firstID // as watch does

	cmd := model.follow(firstID)
	model.Update(cmd())
	wantShown(t, model, "[0] Session events",
		"· SessionStarted on EVSE 2")

	// The events do not come again, so they stay on the screen.
	model.Update(trafficMsg{from: model.traffic, messages: nil})
	model.retry()
	wantShown(t, model, "SessionStarted", "live")
}

func TestFollow(t *testing.T) {
	t.Parallel()

	model := serve(t, &server{hasFleet: true})
	finish(model, model.look())

	cmd := model.follow(firstID)
	for deadline := time.Now().Add(waitLimit); len(
		model.traffic.messages) < 2 && time.Now().Before(deadline); {
		_, cmd = model.Update(cmd())
	}

	for index, want := range []string{"{}", "CALLERROR InternalError "} {
		got := model.traffic.messages[index]
		if got.Action != "Heartbeat" || got.Content != want {
			t.Errorf("message %d: got %+v, want %q", index, got.Named, want)
		}
	}

	finish(model, model.follow(secondID))

	if !model.traffic.ended {
		t.Error("the messages of a station that is not up did not end")
	}
}

// colorCodes matches the escape sequences of the colors.
var colorCodes = regexp.MustCompile("\x1b\\[[0-9;]*m")

// wantShown checks that the screen has each text.
func wantShown(t *testing.T, model *Model, texts ...string) {
	t.Helper()

	shown := colorCodes.ReplaceAllString(model.View().Content, "")
	for _, text := range texts {
		if !strings.Contains(shown, text) {
			t.Errorf("screen does not show %q:\n%s", text, shown)
		}
	}
}

// The list of actions asks for a card, goes on with it, and shows the fault
// that it raised.
func TestActionList_single(t *testing.T) {
	t.Parallel()

	fake := &server{singles: []*vevseapi.StationInfo{
		{StationId: newID, State: isUp, Evses: 1},
	}}
	model := serve(t, fake)
	finish(model, model.look())

	typed(model, "A\n") // start: plug in, show the card
	typed(model, "AABB\n")
	wantShown(t, model, "done: Start: plug in, show the card on cp009")

	want := []string{"plug-in cp009 1", showsAABB}
	if !slices.Equal(fake.asked, want) {
		t.Errorf("server was asked %q, want %q", fake.asked, want)
	}

	typed(model, "G\n") // the last fault
	wantShown(t, model, "● permanent", "script: clear-fault permanent")
}

// Without an answer the stations stay on the screen, with their marks. An
// older server does not know the call.
func TestCalls_noList(t *testing.T) {
	t.Parallel()

	fake := &server{singles: []*vevseapi.StationInfo{
		{StationId: newID, State: isUp, Evses: 1},
	}}
	model := serve(t, fake)
	finish(model, model.look())
	typed(model, " ")

	fake.listErr = status.Error(codes.Unavailable, "too busy")

	finish(model, model.look())
	wantShown(t, model, newID, "no answer")

	if !model.marked[newID] {
		t.Error("the mark is gone")
	}

	fake.listErr = status.Error(codes.Unimplemented, "unknown")

	finish(model, model.look())
	wantShown(t, model, "No station runs.")
}

// A station can start again with fewer EVSEs than before.
func TestCalls_fewerEVSEs(t *testing.T) {
	t.Parallel()

	fake := &server{singles: []*vevseapi.StationInfo{
		{StationId: newID, State: isUp, Evses: 2},
	}}
	model := serve(t, fake)
	finish(model, model.look())
	typed(model, "e")
	wantShown(t, model, "2 of 2")

	fake.singles[0].Evses = 1

	finish(model, model.look())
	wantShown(t, model, "1 of 1")
}
