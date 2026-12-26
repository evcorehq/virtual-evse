//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package tui

import (
	"context"
	"net"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const waitLimit = 5 * time.Second

// server is a hand-written vevse serve. It has no fleet until StartFleet,
// and passes on what it was asked.
type server struct {
	vevseapi.UnimplementedFleetServiceServer
	vevseapi.UnimplementedStationServiceServer

	hasFleet bool
	asked    []string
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
		Speed: 1, Stations: []*vevseapi.FleetStation{
			{StationId: "cp001", State: "idle"},
			{StationId: "cp002", State: "idle"},
		},
	}}, nil
}

func (s *server) StartFleet(
	_ context.Context, req *vevseapi.StartFleetRequest,
) (*vevseapi.StartFleetResponse, error) {
	s.hasFleet = true
	s.asked = append(s.asked, "start "+req.GetScript())

	return &vevseapi.StartFleetResponse{}, nil
}

func (s *server) DoAction(
	_ context.Context, req *vevseapi.DoActionRequest,
) (*vevseapi.DoActionResponse, error) {
	s.asked = append(s.asked, req.GetAction())
	s.asked = append(s.asked, req.GetStationIds()...)

	return &vevseapi.DoActionResponse{}, nil
}

func (s *server) SetFleetSpeed(
	context.Context, *vevseapi.SetFleetSpeedRequest,
) (*vevseapi.SetFleetSpeedResponse, error) {
	s.asked = append(s.asked, "speed")

	return &vevseapi.SetFleetSpeedResponse{}, nil
}

func (s *server) StopFleet(
	context.Context, *vevseapi.StopFleetRequest,
) (*vevseapi.StopFleetResponse, error) {
	s.hasFleet = false
	s.asked = append(s.asked, "stop")

	return &vevseapi.StopFleetResponse{}, nil
}

// WatchMessages sends a request and its answer, and ends for cp002.
func (*server) WatchMessages(
	req *vevseapi.WatchMessagesRequest,
	stream grpc.ServerStreamingServer[vevseapi.WatchMessagesResponse],
) error {
	if req.GetStationId() == "cp002" {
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

	model := NewModel(t.Context(), Config{
		Fleets:   vevseapi.NewFleetServiceClient(conn),
		Stations: vevseapi.NewStationServiceClient(conn),
		Server:   listener.Addr().String(),
		Fields:   []Field{{Label: "script", Hint: "", Value: "plug-in"}},
		Plan: func(values []string) (*vevseapi.StartFleetRequest, error) {
			return &vevseapi.StartFleetRequest{Script: values[0]}, nil
		},
	})
	model.Update(tea.WindowSizeMsg{Width: minWidth, Height: minHeight})

	return model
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

	want := []string{
		"start plug-in", "plug-in", "cp001", "unplug", "speed", "stop",
	}
	if !slices.Equal(fake.asked, want) {
		t.Errorf("server was asked %q, want %q", fake.asked, want)
	}

	if model.fleet != nil || model.notice.failed {
		t.Errorf("fleet %v, notice %+v", model.fleet, model.notice)
	}
}

func TestFollow(t *testing.T) {
	t.Parallel()

	model := serve(t, &server{hasFleet: true})
	finish(model, model.look())

	cmd := model.follow("cp001")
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

	finish(model, model.follow("cp002"))

	if !model.traffic.ended {
		t.Error("the messages of a station that is not up did not end")
	}
}
