// SPDX-License-Identifier: MIT

// Package remote drives one station of a vevse server over the gRPC API
// (vevse.v1.StationService), with the methods of station.Station.
//
// So a script or the terminal interface drives a station of a server the same
// way as one in its own process. Each call has a deadline of its own,
// except Reboot, Events and Messages, which end with the context of the caller.
// An error keeps the gRPC status of the server.
package remote

import (
	"context"
	"math"
	"slices"
	"time"

	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/station"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Station is one started station of a vevse server. Its methods are safe
// for concurrent use. An error is the one of the client function, or the
// gRPC status of the server.
type Station struct {
	id     string
	client func() (vevseapi.StationServiceClient, error)
}

// New returns the station with the identity id. It calls client for each
// action, so the connection can come and go.
func New(
	id string,
	client func() (vevseapi.StationServiceClient, error),
) *Station {
	return &Station{id: id, client: client}
}

// callWait bounds one action. The station only passes a command on to
// EVerest, so a server that does not answer in this time is stuck.
const callWait = 10 * time.Second

// PlugIn connects a car to the EVSE.
func (s *Station) PlugIn(evse int) error {
	return s.do(func(
		ctx context.Context, client vevseapi.StationServiceClient,
	) error {
		_, err := client.PlugIn(ctx, &vevseapi.PlugInRequest{
			StationId: s.id, Evse: int32Of(evse),
		})

		return err //nolint:wrapcheck // keeps the gRPC status
	})
}

// Unplug disconnects the car from the EVSE.
func (s *Station) Unplug(evse int) error {
	return s.do(func(
		ctx context.Context, client vevseapi.StationServiceClient,
	) error {
		_, err := client.Unplug(ctx, &vevseapi.UnplugRequest{
			StationId: s.id, Evse: int32Of(evse),
		})

		return err //nolint:wrapcheck // keeps the gRPC status
	})
}

// SetDemand changes the power the car at the EVSE draws.
func (s *Station) SetDemand(evse int, demand carsim.Demand) error {
	return s.do(func(
		ctx context.Context, client vevseapi.StationServiceClient,
	) error {
		_, err := client.SetDemand(ctx, &vevseapi.SetDemandRequest{
			StationId: s.id, Evse: int32Of(evse),
			Demand: DemandOf(demand),
		})

		return err //nolint:wrapcheck // keeps the gRPC status
	})
}

// Pause makes the car at the EVSE stop drawing power.
func (s *Station) Pause(evse int) error {
	return s.do(func(
		ctx context.Context, client vevseapi.StationServiceClient,
	) error {
		_, err := client.Pause(ctx, &vevseapi.PauseRequest{
			StationId: s.id, Evse: int32Of(evse),
		})

		return err //nolint:wrapcheck // keeps the gRPC status
	})
}

// Resume makes a paused car draw its demand again.
func (s *Station) Resume(evse int) error {
	return s.do(func(
		ctx context.Context, client vevseapi.StationServiceClient,
	) error {
		_, err := client.Resume(ctx, &vevseapi.ResumeRequest{
			StationId: s.id, Evse: int32Of(evse),
		})

		return err //nolint:wrapcheck // keeps the gRPC status
	})
}

// CarFault makes the car at the EVSE leak current to earth.
func (s *Station) CarFault(evse int) error {
	return s.do(func(
		ctx context.Context, client vevseapi.StationServiceClient,
	) error {
		_, err := client.CarFault(ctx, &vevseapi.CarFaultRequest{
			StationId: s.id, Evse: int32Of(evse),
		})

		return err //nolint:wrapcheck // keeps the gRPC status
	})
}

// NetworkDown cuts the connection to the CSMS.
func (s *Station) NetworkDown() error {
	return s.do(func(
		ctx context.Context, client vevseapi.StationServiceClient,
	) error {
		_, err := client.NetworkDown(ctx, &vevseapi.NetworkDownRequest{
			StationId: s.id,
		})

		return err //nolint:wrapcheck // keeps the gRPC status
	})
}

// NetworkUp brings the connection to the CSMS back.
func (s *Station) NetworkUp() error {
	return s.do(func(
		ctx context.Context, client vevseapi.StationServiceClient,
	) error {
		_, err := client.NetworkUp(ctx, &vevseapi.NetworkUpRequest{
			StationId: s.id,
		})

		return err //nolint:wrapcheck // keeps the gRPC status
	})
}

// Reboot cuts the power of the station and starts it again. ctx bounds all
// of it.
func (s *Station) Reboot(ctx context.Context) error {
	client, err := s.client()
	if err != nil {
		return err
	}

	_, err = client.RebootStation(ctx, &vevseapi.RebootStationRequest{
		StationId: s.id,
	})

	return err //nolint:wrapcheck // keeps the gRPC status
}

// stateStopped is the state in ListStations of a station that ended by itself.
const stateStopped = "stopped"

// HasEnded reports whether the server says that the station ended by itself. It
// is false without an answer, and with a server that does not list stations.
func (s *Station) HasEnded(ctx context.Context) bool {
	client, err := s.client()
	if err != nil {
		return false
	}

	list, err := client.ListStations(ctx, &vevseapi.ListStationsRequest{})
	if err != nil {
		return false
	}

	return slices.ContainsFunc(list.GetStations(),
		func(info *vevseapi.StationInfo) bool {
			return info.GetStationId() == s.id &&
				info.GetState() == stateStopped
		})
}

// PresentToken shows an identification token at the EVSE.
func (s *Station) PresentToken(evse int, token station.Token) error {
	return s.do(func(
		ctx context.Context, client vevseapi.StationServiceClient,
	) error {
		_, err := client.PresentToken(ctx, &vevseapi.PresentTokenRequest{
			StationId: s.id, Evse: int32Of(evse),
			Token: &vevseapi.Token{Value: token.Value, Type: token.Type},
		})

		return err //nolint:wrapcheck // keeps the gRPC status
	})
}

// Events streams the session events of the station until ctx ends or the
// station stops; then the channel closes. It returns once the station has
// registered the caller, so no event after that is missed.
func (s *Station) Events(ctx context.Context) (<-chan station.Event, error) {
	client, err := s.client()
	if err != nil {
		return nil, err
	}

	stream, err := client.WatchEvents(ctx, &vevseapi.WatchEventsRequest{
		StationId: s.id,
	})
	if err != nil {
		return nil, err //nolint:wrapcheck // keeps the gRPC status
	}

	err = awaitHeader(stream)
	if err != nil {
		return nil, err
	}

	return forward(ctx, stream.Recv, eventOf), nil
}

// Messages streams the OCPP-J messages of the station, all of them since
// its start, until ctx ends or the station stops; then the channel closes.
func (s *Station) Messages(
	ctx context.Context,
) (<-chan station.Message, error) {
	client, err := s.client()
	if err != nil {
		return nil, err
	}

	stream, err := client.WatchMessages(ctx, &vevseapi.WatchMessagesRequest{
		StationId: s.id,
	})
	if err != nil {
		return nil, err //nolint:wrapcheck // keeps the gRPC status
	}

	err = awaitHeader(stream)
	if err != nil {
		return nil, err
	}

	return forward(ctx, stream.Recv, messageOf), nil
}

// awaitHeader waits for the header, which the server sends once it has the
// station and has registered the caller. A server that refuses the call sends
// none. grpc then gives no error either: only Recv has it.
func awaitHeader[Response any](
	stream grpc.ServerStreamingClient[Response],
) error {
	header, err := stream.Header()
	if err == nil && header == nil {
		_, err = stream.Recv()
	}

	return err //nolint:wrapcheck // keeps the gRPC status
}

// do runs one call.
func (s *Station) do(
	call func(context.Context, vevseapi.StationServiceClient) error,
) error {
	client, err := s.client()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), callWait)
	defer cancel()

	return call(ctx, client)
}

// forward copies a stream to a channel until the stream or ctx ends.
func forward[From, To any](
	ctx context.Context,
	recv func() (From, error),
	convert func(From) To,
) <-chan To {
	out := make(chan To)

	go func() {
		defer close(out)

		for msg, err := recv(); err == nil; msg, err = recv() {
			select {
			case out <- convert(msg):
			case <-ctx.Done():
				return
			}
		}
	}()

	return out
}

func eventOf(msg *vevseapi.WatchEventsResponse) station.Event {
	return station.Event{
		EVSE:      int(msg.GetEvse()),
		Name:      station.EventName(msg.GetName()),
		SessionID: msg.GetSessionId(),
		Time:      timeOf(msg.GetTime()),
	}
}

func messageOf(msg *vevseapi.WatchMessagesResponse) station.Message {
	return station.Message{
		Time: timeOf(msg.GetTime()),
		Sent: msg.GetSent(),
		Text: msg.GetText(),
	}
}

func timeOf(stamp *timestamppb.Timestamp) time.Time {
	if stamp == nil {
		return time.Time{}
	}

	return stamp.AsTime()
}

// int32Of returns a number of EVSEs or phases as the API has it. A number
// that does not fit becomes 0, which the server refuses.
func int32Of(number int) int32 {
	if number < noEVSE || number > math.MaxInt32 {
		return noEVSE
	}

	return int32(number)
}

// noEVSE is an EVSE number that names none.
const noEVSE = 0

// DemandOf returns the demand as the API has it.
func DemandOf(demand carsim.Demand) *vevseapi.Demand {
	return &vevseapi.Demand{
		CurrentA: demand.CurrentA,
		Phases:   int32Of(demand.Phases),
	}
}
