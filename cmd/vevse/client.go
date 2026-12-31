// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/evcorehq/virtual-evse/internal/tui"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"github.com/spf13/cobra"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Defaults of the client flags.
const (
	defaultCurrentA = 16
	defaultPhases   = 3
	defaultTokenTyp = "ISO14443"
	firstEVSE       = 1
	flagStation     = "station"
	cmdList         = "list"
)

// target is a station and an EVSE, from the flags.
type target struct {
	station string
	evse    int32
}

// stationFlag adds the required --station flag.
func (t *target) stationFlag(cmd *cobra.Command) {
	cmd.Flags().StringVar(&t.station, flagStation, "", "station identity")
	_ = cmd.MarkFlagRequired(flagStation) // the flag exists
}

// evseFlags adds --station and --evse.
func (t *target) evseFlags(cmd *cobra.Command) {
	t.stationFlag(cmd)
	t.evseFlag(cmd)
}

func (t *target) evseFlag(cmd *cobra.Command) {
	cmd.Flags().Int32Var(&t.evse, tui.EVSELabel, firstEVSE, "EVSE number")
}

// demandFlags are the --current and --phases flags.
type demandFlags struct {
	currentA float64
	phases   int32
}

func (d *demandFlags) flags(cmd *cobra.Command) {
	cmd.Flags().Float64Var(&d.currentA, "current", defaultCurrentA,
		"current per phase the car draws, in ampere")
	cmd.Flags().Int32Var(&d.phases, "phases", defaultPhases,
		"phases the car uses: 1 or 3")
}

func (d *demandFlags) demand() *vevseapi.Demand {
	return &vevseapi.Demand{CurrentA: d.currentA, Phases: d.phases}
}

// action runs one client call with a connected client.
func action(
	opts *options,
	name string,
	stationID func() string,
	call func(context.Context, vevseapi.StationServiceClient) error,
) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, _ []string) error {
		client, closeConn, err := opts.client(cmd.Context())
		if err != nil {
			return err
		}
		defer closeConn()

		err = call(cmd.Context(), client)
		if err != nil {
			return err
		}

		return opts.done(name, stationID())
	}
}

func newStationCmd(opts *options) *cobra.Command {
	station := newGroup(flagStation, "Start and stop stations", "")

	var stopTarget target

	stop := &cobra.Command{
		Use:   "stop",
		Short: "Stop a station",
		Args:  cobra.NoArgs,
	}
	stopTarget.stationFlag(stop)
	stop.RunE = action(opts, "stopped", stationOf(&stopTarget),
		func(ctx context.Context, client vevseapi.StationServiceClient) error {
			_, err := client.StopStation(ctx, &vevseapi.StopStationRequest{
				StationId: stopTarget.station,
			})

			return err //nolint:wrapcheck // keeps the gRPC status
		})

	station.AddCommand(newStationStart(opts), stop, newReboot(opts),
		newStationList(opts))

	return station
}

// stationFlags are the flags that describe a single station.
type stationFlags struct {
	profile string
	charger chargerFlag
	relay   bool
	demand  demandFlags
	files   certificateFlags
}

func (s *stationFlags) flags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&s.profile, flagProfile, "", "profile file")
	s.charger.flag(cmd)
	s.demand.flags(cmd)
	s.files.flags(cmd)
	cmd.Flags().BoolVar(&s.relay, "relay", false,
		"put a relay before the CSMS, so that vevse network can cut the "+
			"connection")
}

// request reads the profile and returns the station to start.
func (s *stationFlags) request() (*vevseapi.StartStationRequest, error) {
	prof := new(vevseapi.Profile)

	err := readProfile(s.profile, prof)
	if err != nil {
		return nil, err
	}

	s.charger.fill(prof)

	err = s.files.read(prof)
	if err != nil {
		return nil, err
	}

	return &vevseapi.StartStationRequest{
		Profile: prof, Demand: s.demand.demand(), Relay: s.relay,
	}, nil
}

func newStationStart(opts *options) *cobra.Command {
	var (
		station   stationFlags
		stationID string
	)

	start := &cobra.Command{
		Use:   "start",
		Short: "Start a station from a profile file (JSON)",
		Long: "start reads the profile file here and sends its content, " +
			"so the server can run anywhere. The file holds the fields " +
			"of vevse.v1.Profile, for example " +
			`{"ocppVersion":"1.6","stationId":"cp001",...}.`,
		Args: cobra.NoArgs,
	}
	station.flags(start)
	_ = start.MarkFlagRequired(flagProfile) // the flag exists

	start.RunE = action(opts, "started", func() string { return stationID },
		func(ctx context.Context, client vevseapi.StationServiceClient) error {
			req, err := station.request()
			if err != nil {
				return err
			}

			stationID = req.GetProfile().GetStationId()
			_, err = client.StartStation(ctx, req)

			return err //nolint:wrapcheck // keeps the gRPC status
		})

	return start
}

func newStationList(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   cmdList,
		Short: "Print every station of the server, also those of a fleet",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, closeConn, err := opts.client(cmd.Context())
			if err != nil {
				return err
			}
			defer closeConn()

			got, err := client.ListStations(cmd.Context(),
				&vevseapi.ListStationsRequest{})
			if err != nil {
				return err //nolint:wrapcheck // keeps the gRPC status
			}

			return opts.printProto(got, stationsText(got.GetStations()))
		},
	}
}

// stationsText returns a line per station.
func stationsText(stations []*vevseapi.StationInfo) string {
	if len(stations) == noEnd {
		return "no station runs"
	}

	yesNo := map[bool]string{true: "yes", false: "no"}
	lines := make([]string, minWidth, header+len(stations))
	lines = append(lines, "STATION\tOCPP\tSTATE\tEVSES\tRELAY\tFLEET")

	for _, one := range stations {
		lines = append(lines, fmt.Sprintf("%s\t%s\t%s\t%d\t%s\t%s",
			one.GetStationId(), one.GetOcppVersion(), one.GetState(),
			one.GetEvses(), yesNo[one.GetRelay()], yesNo[one.GetInFleet()]))
	}

	return table(lines)
}

func newReboot(opts *options) *cobra.Command {
	var where target

	reboot := &cobra.Command{
		Use:   "reboot",
		Short: "Cut the power of a station and start it again",
		Long: "reboot returns once every EVSE is up again. No car is " +
			"plugged in afterwards.",
		Args: cobra.NoArgs,
	}
	where.stationFlag(reboot)
	reboot.RunE = action(opts, "rebooted", stationOf(&where),
		func(ctx context.Context, client vevseapi.StationServiceClient) error {
			_, err := client.RebootStation(ctx,
				&vevseapi.RebootStationRequest{StationId: where.station})

			return err //nolint:wrapcheck // keeps the gRPC status
		})

	return reboot
}

func stationOf(t *target) func() string {
	return func() string { return t.station }
}

func readProfile(path string, prof *vevseapi.Profile) error {
	data, err := os.ReadFile(path) //nolint:gosec // the user's own file
	if err != nil {
		return fmt.Errorf("%w: %w", errUsage, err)
	}

	return parseProfile(path, data, prof)
}

// parseProfile reads the JSON of a profile. path names it in an error.
func parseProfile(path string, data []byte, prof *vevseapi.Profile) error {
	err := protojson.Unmarshal(data, prof)
	if err != nil {
		return fmt.Errorf("%w: profile %s: %w", errUsage, path, err)
	}

	return nil
}

// evseCall is one EVSE action of the client.
type evseCall func(
	ctx context.Context,
	client vevseapi.StationServiceClient,
	at target,
) error

func evseCommand(
	opts *options,
	use, short, done string,
	call evseCall,
) *cobra.Command {
	var where target

	cmd := &cobra.Command{Use: use, Short: short, Args: cobra.NoArgs}
	where.evseFlags(cmd)
	cmd.RunE = action(opts, done, stationOf(&where),
		func(ctx context.Context, client vevseapi.StationServiceClient) error {
			return call(ctx, client, where)
		})

	return cmd
}

func newEVSECmd(opts *options) *cobra.Command {
	evse := newGroup("evse", "Drive the car at an EVSE", "")

	var demand demandFlags

	setDemand := evseCommand(opts, "demand",
		"Change the power the car draws", "demand set",
		func(ctx context.Context, client vevseapi.StationServiceClient,
			at target,
		) error {
			_, err := client.SetDemand(ctx, &vevseapi.SetDemandRequest{
				StationId: at.station, Evse: at.evse, Demand: demand.demand(),
			})

			return err //nolint:wrapcheck // keeps the gRPC status
		})
	demand.flags(setDemand)

	evse.AddCommand(
		evseCommand(opts, "plug-in", "Plug a car in", "plugged in",
			func(ctx context.Context, client vevseapi.StationServiceClient,
				at target,
			) error {
				_, err := client.PlugIn(ctx, &vevseapi.PlugInRequest{
					StationId: at.station, Evse: at.evse,
				})

				return err //nolint:wrapcheck // keeps the gRPC status
			}),
		evseCommand(opts, "unplug", "Unplug the car", "unplugged",
			func(ctx context.Context, client vevseapi.StationServiceClient,
				at target,
			) error {
				_, err := client.Unplug(ctx, &vevseapi.UnplugRequest{
					StationId: at.station, Evse: at.evse,
				})

				return err //nolint:wrapcheck // keeps the gRPC status
			}),
		evseCommand(opts, "pause", "Make the car stop drawing power", "paused",
			func(ctx context.Context, client vevseapi.StationServiceClient,
				at target,
			) error {
				_, err := client.Pause(ctx, &vevseapi.PauseRequest{
					StationId: at.station, Evse: at.evse,
				})

				return err //nolint:wrapcheck // keeps the gRPC status
			}),
		evseCommand(opts, "resume", "Make a paused car draw again", "resumed",
			func(ctx context.Context, client vevseapi.StationServiceClient,
				at target,
			) error {
				_, err := client.Resume(ctx, &vevseapi.ResumeRequest{
					StationId: at.station, Evse: at.evse,
				})

				return err //nolint:wrapcheck // keeps the gRPC status
			}),
		newCarFault(opts),
		setDemand,
	)

	return evse
}

func newCarFault(opts *options) *cobra.Command {
	return evseCommand(opts, "car-fault",
		"Make the car leak current to earth, until it is unplugged",
		"car fault set",
		func(ctx context.Context, client vevseapi.StationServiceClient,
			at target,
		) error {
			_, err := client.CarFault(ctx, &vevseapi.CarFaultRequest{
				StationId: at.station, Evse: at.evse,
			})

			return err //nolint:wrapcheck // keeps the gRPC status
		})
}

func newTokenCmd(opts *options) *cobra.Command {
	token := newGroup("token", "Present identification", "")

	var value, kind string

	present := evseCommand(opts, "present",
		"Hold a token, such as an RFID card, to the reader",
		"token presented",
		func(ctx context.Context, client vevseapi.StationServiceClient,
			at target,
		) error {
			_, err := client.PresentToken(ctx, &vevseapi.PresentTokenRequest{
				StationId: at.station,
				Evse:      at.evse,
				Token:     &vevseapi.Token{Value: value, Type: kind},
			})

			return err //nolint:wrapcheck // keeps the gRPC status
		})
	present.Flags().StringVar(&value, "id", "", "token id, such as a card UID")
	_ = present.MarkFlagRequired("id") // the flag exists
	present.Flags().StringVar(&kind, "type", defaultTokenTyp, "token type")

	token.AddCommand(present)

	return token
}

func newEventsCmd(opts *options) *cobra.Command {
	var where target

	cmd := &cobra.Command{
		Use:   "events",
		Short: "Print the session events of a station until stopped",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, closeConn, err := opts.client(cmd.Context())
			if err != nil {
				return err
			}
			defer closeConn()

			stream, err := client.WatchEvents(cmd.Context(),
				&vevseapi.WatchEventsRequest{StationId: where.station})
			if err != nil {
				return err //nolint:wrapcheck // keeps the gRPC status
			}

			return printStream(cmd.Context(), stream.Recv,
				func(event *vevseapi.WatchEventsResponse) error {
					return printEvent(opts, event)
				})
		},
	}
	where.stationFlag(cmd)

	return cmd
}

// eventJSON is one event in JSON output. The names are those of the
// .proto file.
//
//nolint:tagliatelle // see above
type eventJSON struct {
	EVSE      int32  `json:"evse"`
	Name      string `json:"name"`
	SessionID string `json:"session_id"`
	Time      string `json:"time,omitempty"`
}

// printStream prints messages until the stream ends or the user stops the
// command, which ends ctx and is not an error.
func printStream[Message any](
	ctx context.Context,
	recv func() (Message, error),
	show func(Message) error,
) error {
	for {
		msg, err := recv()

		switch {
		case ctx.Err() != nil, errors.Is(err, io.EOF):
			return nil //nolint:nilerr // a stop by the user is no error
		case err != nil:
			return err
		}

		err = show(msg)
		if err != nil {
			return err
		}
	}
}

// timeText returns the time as RFC 3339, or "" for none.
func timeText(stamp *timestamppb.Timestamp) string {
	if stamp == nil {
		return ""
	}

	return stamp.AsTime().Format(time.RFC3339Nano)
}

func printEvent(opts *options, event *vevseapi.WatchEventsResponse) error {
	stamp := timeText(event.GetTime())

	return opts.print(fmt.Sprintf("%s evse %d %s %s", stamp,
		event.GetEvse(), event.GetName(), event.GetSessionId()),
		eventJSON{
			EVSE:      event.GetEvse(),
			Name:      event.GetName(),
			SessionID: event.GetSessionId(),
			Time:      stamp,
		})
}
