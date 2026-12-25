// SPDX-License-Identifier: MIT

package container

import (
	"context"
	"time"

	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/station"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/grpc"
)

// callWait bounds one action. The station only passes a command on to
// EVerest, so a container that does not answer in this time is stuck.
const callWait = 10 * time.Second

// do runs one call on the running station. Its error is
// [station.ErrNotRunning] or the gRPC status of the container.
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

// PlugIn connects a car to the EVSE.
func (s *Station) PlugIn(evse int) error {
	return s.do(func(
		ctx context.Context, client vevseapi.StationServiceClient,
	) error {
		_, err := client.PlugIn(ctx, &vevseapi.PlugInRequest{
			StationId: s.cfg.Profile.StationID, Evse: evseNumber(evse),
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
			StationId: s.cfg.Profile.StationID, Evse: evseNumber(evse),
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
			StationId: s.cfg.Profile.StationID, Evse: evseNumber(evse),
			Demand: demandOf(demand),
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
			StationId: s.cfg.Profile.StationID, Evse: evseNumber(evse),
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
			StationId: s.cfg.Profile.StationID, Evse: evseNumber(evse),
		})

		return err //nolint:wrapcheck // keeps the gRPC status
	})
}

// PresentToken shows an identification token at the EVSE.
func (s *Station) PresentToken(evse int, token station.Token) error {
	return s.do(func(
		ctx context.Context, client vevseapi.StationServiceClient,
	) error {
		_, err := client.PresentToken(ctx, &vevseapi.PresentTokenRequest{
			StationId: s.cfg.Profile.StationID, Evse: evseNumber(evse),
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
		StationId: s.cfg.Profile.StationID,
	})
	if err != nil {
		return nil, err //nolint:wrapcheck // keeps the gRPC status
	}

	_, err = stream.Header() // sent once the watcher is registered
	if err != nil {
		return nil, err //nolint:wrapcheck // keeps the gRPC status
	}

	out := make(chan station.Event)

	go forward(ctx, stream, out)

	return out, nil
}

// forward copies the stream to out until the station stops or ctx ends.
func forward(
	ctx context.Context,
	stream grpc.ServerStreamingClient[vevseapi.WatchEventsResponse],
	out chan<- station.Event,
) {
	defer close(out)

	for {
		msg, err := stream.Recv()
		if err != nil {
			return
		}

		select {
		case out <- eventOf(msg):
		case <-ctx.Done():
			return
		}
	}
}

func eventOf(msg *vevseapi.WatchEventsResponse) station.Event {
	event := station.Event{
		EVSE:      int(msg.GetEvse()),
		Name:      station.EventName(msg.GetName()),
		SessionID: msg.GetSessionId(),
		Time:      time.Time{},
	}
	if msg.GetTime() != nil {
		event.Time = msg.GetTime().AsTime()
	}

	return event
}
