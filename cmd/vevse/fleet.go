// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/evcorehq/virtual-evse/chance"
	"github.com/evcorehq/virtual-evse/fleet"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/script"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"github.com/spf13/cobra"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"
)

const (
	flagCount    = "count"
	flagAll      = "all"
	space        = " "
	flagProfile  = "profile"
	flagCSMS     = "csms-url"
	everyVersion = ""
	defaultRamp  = time.Minute
	normalSpeed  = 1
	onlyEVSE     = 1 // a station of a fleet has no more
	oneSession   = 1
	noEnd        = 0
	noSeed       = 0
	safeCount    = 0
	speedArg     = 0
	lastOne      = 1
	pollEvery    = time.Second
	stopLimit    = 3 * time.Minute
)

// planFlags are the flags that describe a fleet.
type planFlags struct {
	config   string
	inside   map[string]string // the texts that the config file holds itself
	profile  string
	charger  chargerFlag
	ocpp     string
	shuffle  bool
	csmsURLs string
	count    int32
	script   string
	cars     string
	sessions int32
	ramp     time.Duration
	speed    int32
	random   string
	seed     uint64
	force    bool
	demand   demandFlags
	pems     authorityFlags
	enrol    enrolFlags
}

// who adds the flags that give the identities.
func (p *planFlags) who(cmd *cobra.Command) {
	cmd.Flags().StringVarP(&p.config, flagConfig, "f", "",
		"YAML file with these flags as keys; a flag of the command line "+
			"wins over the file")
	cmd.PreRunE = p.loadConfig
	cmd.Flags().StringVar(&p.profile, flagProfile, "",
		"profile file; its stationId is the start of each identity")
	cmd.Flags().StringVar(&p.ocpp, "ocpp", "",
		"OCPP versions that the stations take in sequence, such as "+
			"1.6,2.0.1,2.1; empty takes the version of the profile")
	cmd.Flags().BoolVar(&p.shuffle, "ocpp-random", false,
		"give each station one of the --ocpp versions at random")
	cmd.Flags().Uint64Var(&p.seed, "seed", noSeed,
		"seed of the random versions, cars and events, to repeat a run; "+
			"0 chooses one")
}

// versions returns the versions of --ocpp, or none.
func (p *planFlags) versions() []string {
	return listOf(p.ocpp)
}

// listOf splits a list at its commas and spaces.
func listOf(text string) []string {
	return strings.FieldsFunc(text, func(char rune) bool {
		return char == ',' || unicode.IsSpace(char)
	})
}

// connect puts the addresses of --csms-url in the plan.
func (p *planFlags) connect(req *vevseapi.StartFleetRequest) error {
	seen := map[string]bool{}

	for _, text := range listOf(p.csmsURLs) {
		one := addressOf(text)
		if seen[one.version] {
			return fmt.Errorf("%w: --csms-url has two addresses for the "+
				"same stations", errUsage)
		}

		seen[one.version] = true

		if one.version == everyVersion {
			req.Profile.CsmsUrl = one.csmsURL
		} else {
			req.CsmsUrls[one.version] = one.csmsURL
		}
	}

	return nil
}

// address is the CSMS address of one OCPP version, or of every one.
type address struct {
	version, csmsURL string
}

// addressOf reads URL or VERSION=URL. A URL can have a "=" too, after its
// scheme.
func addressOf(text string) address {
	version, csmsURL, found := strings.Cut(text, "=")
	if !found || strings.Contains(version, ":") {
		return address{version: everyVersion, csmsURL: text}
	}

	return address{version: version, csmsURL: csmsURL}
}

// all adds every flag.
func (p *planFlags) all(cmd *cobra.Command, sessions int32) {
	p.who(cmd)
	p.charger.flag(cmd)
	cmd.Flags().Int32Var(&p.count, flagCount, safeCount,
		"number of stations, at most 100; 0 takes the safe number")
	cmd.Flags().BoolVar(&p.force, "force", false,
		"allow more stations than the safe number")
	cmd.Flags().StringVar(&p.script, flagScript, "",
		"script that each station runs once per session")
	cmd.Flags().StringVar(&p.cars, flagCars, "",
		"YAML file with cars, in place of --script: each session draws "+
			"one car and runs its script")
	cmd.Flags().StringVar(&p.csmsURLs, flagCSMS, "",
		"address of the CSMS, in place of the one in the profile: "+
			"URL for all stations, or VERSION=URL,VERSION=URL")
	cmd.Flags().Int32Var(&p.sessions, "sessions", sessions,
		"sessions per station; 0 goes on until the fleet stops")
	cmd.Flags().DurationVar(&p.ramp, "ramp", defaultRamp,
		"time over which the stations start")
	cmd.Flags().Int32Var(&p.speed, "speed", normalSpeed,
		"speed of the waits in the script, 1 to 10")
	cmd.Flags().StringVar(&p.random, flagRandom, "",
		"file with the random events, one per line, such as "+
			`"5% unplug-early": the chance per charging session`)
	p.demand.flags(cmd)
	p.pems.flags(cmd)
	p.enrol.flags(cmd)
}

// request reads the files and returns the plan.
func (p *planFlags) request() (*vevseapi.StartFleetRequest, error) {
	req := &vevseapi.StartFleetRequest{
		Profile: new(vevseapi.Profile), Demand: p.demand.demand(),
		Count: p.count, Script: "", Sessions: p.sessions,
		Ramp: durationpb.New(p.ramp), Speed: p.speed,
		Random: "", Seed: p.seed, Force: p.force,
		OcppVersions: p.versions(), RandomVersions: p.shuffle,
		CsmsUrls: map[string]string{}, Cars: nil, StationCa: nil,
		Enrolment: p.enrol.enrolment(),
	}

	err := p.readProfile(req.GetProfile())
	if err != nil {
		return nil, err
	}

	if p.charger.fill(req.GetProfile()) {
		req.Profile.Evses = onlyEVSE
	}

	err = p.connect(req)
	if err != nil {
		return nil, err
	}

	err = p.pems.read(req)
	if err != nil {
		return nil, err
	}

	req.Cars, err = p.readCars()
	if err != nil {
		return nil, err
	}

	// The server parses the files again. Here an error names the file.
	req.Script, err = p.readChecked(p.script, checkScript)
	if err != nil {
		return nil, err
	}

	req.Random, err = p.readChecked(p.random, func(text io.Reader) error {
		_, err := chance.Parse(text)

		return err //nolint:wrapcheck // readChecked wraps it
	})

	return req, err
}

func checkScript(text io.Reader) error {
	_, err := script.Parse(text)

	return err //nolint:wrapcheck // readChecked wraps it
}

// readChecked returns the content of a file that check accepts, or nothing
// without a path.
func (p *planFlags) readChecked(
	path string, check func(io.Reader) error,
) (string, error) {
	if path == "" {
		return "", nil
	}

	text, err := p.readFile(path)
	if err != nil {
		return "", err
	}

	err = check(bytes.NewReader(text))
	if err != nil {
		return "", fmt.Errorf("%w: %s: %w", errUsage, path, err)
	}

	return string(text), nil
}

func newFleetCmd(opts *options) *cobra.Command {
	cmd := newGroup("fleet",
		"Run up to 100 stations with a script, or with cars",
		"fleet runs up to 100 stations that share a profile and a script. "+
			"With --cars each session has one of several cars, and with "+
			"--ocpp the stations speak several OCPP versions. More than "+
			"one station needs vevse serve --backend docker. The CSMS "+
			"must know the stations and cards of fleet list.")

	cmd.AddCommand(newFleetStart(opts), newFleetRun(opts),
		newFleetStatus(opts), newFleetDo(opts), newFleetSpeed(opts),
		newFleetStop(opts), newFleetList(opts), newFleetMachine(opts))

	return cmd
}

// fleetAction runs one call of the fleet API.
func fleetAction(
	opts *options,
	call func(context.Context, vevseapi.FleetServiceClient, []string) error,
) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		conn, closeConn, err := opts.connect(cmd.Context())
		if err != nil {
			return err
		}
		defer closeConn()

		return call(cmd.Context(), vevseapi.NewFleetServiceClient(conn), args)
	}
}

// fleetDone reports a successful action on the fleet.
func (o *options) fleetDone(text string) error {
	return o.print(text, map[string]string{
		resultKey: resultOK, resultAction: text,
	})
}

func newFleetStart(opts *options) *cobra.Command {
	var plan planFlags

	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start a fleet and return",
		Args:  cobra.NoArgs,
	}
	plan.all(cmd, noEnd)
	_ = cmd.MarkFlagRequired(flagProfile) // the flag exists
	cmd.RunE = fleetAction(opts, func(
		ctx context.Context, client vevseapi.FleetServiceClient, _ []string,
	) error {
		req, err := plan.request()
		if err != nil {
			return err
		}

		_, err = client.StartFleet(ctx, req)
		if err != nil {
			return err //nolint:wrapcheck // keeps the gRPC status
		}

		return opts.fleetDone("fleet started")
	})

	return cmd
}

func newFleetRun(opts *options) *cobra.Command {
	var plan planFlags

	cmd := &cobra.Command{
		Use:   "run",
		Short: "Run a fleet to its end and print the summary",
		Long: "run starts a fleet, waits until every station has run its " +
			"sessions, stops the fleet and prints the summary. It exits " +
			"with 1 when a session or a station failed, or when the " +
			"machine was too busy for a station.",
		Args: cobra.NoArgs,
	}
	plan.all(cmd, oneSession)
	_ = cmd.MarkFlagRequired(flagProfile) // the flag exists
	cmd.MarkFlagsOneRequired(flagScript, flagCars)
	cmd.RunE = fleetAction(opts, func(
		ctx context.Context, client vevseapi.FleetServiceClient, _ []string,
	) error {
		// A flag can be there and be empty, as from an unset variable.
		switch {
		case plan.sessions <= noEnd:
			return fmt.Errorf("%w: --sessions must be above 0", errUsage)
		case plan.script == "" && plan.cars == "":
			return fmt.Errorf("%w: --script and --cars are empty", errUsage)
		}

		req, err := plan.request()
		if err != nil {
			return err
		}

		return runFleet(ctx, opts, client, req)
	})

	return cmd
}

// runFleet runs a fleet to its end. It stops the fleet also when the user
// stops the command.
func runFleet(
	ctx context.Context,
	opts *options,
	client vevseapi.FleetServiceClient,
	req *vevseapi.StartFleetRequest,
) error {
	_, err := client.StartFleet(ctx, req)
	if err != nil {
		return err //nolint:wrapcheck // keeps the gRPC status
	}

	waitErr := awaitFleet(ctx, client)

	last, err := endFleet(ctx, client)
	if waitErr != nil && status.Code(err) == codes.NotFound {
		return waitErr // another client has stopped the fleet
	}

	if err != nil {
		return errors.Join(waitErr, err)
	}

	err = opts.printProto(last, lastText(last))
	if err != nil {
		return err
	}

	if waitErr != nil {
		return waitErr
	}

	return verdictOf(last)
}

// endFleet stops the fleet even though ctx has ended.
func endFleet(
	ctx context.Context,
	client vevseapi.FleetServiceClient,
) (*vevseapi.Fleet, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopLimit)
	defer cancel()

	last, err := client.StopFleet(ctx, &vevseapi.StopFleetRequest{})

	return last.GetFleet(), err
}

// verdictOf returns why a fleet did not do all its sessions, or nil.
func verdictOf(last *vevseapi.Fleet) error {
	total := totalsOf(last)
	if total.stopped > noEnd {
		return fmt.Errorf("%w: the machine was too busy for %d stations",
			errFailed, total.stopped)
	}

	if total.failed > noEnd || total.down > noEnd {
		return fmt.Errorf("%w: %d sessions and %d stations", errFailed,
			total.failed, total.down)
	}

	return nil
}

// awaitFleet waits until the fleet has finished.
func awaitFleet(
	ctx context.Context,
	client vevseapi.FleetServiceClient,
) error {
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()

	for {
		now, err := client.GetFleet(ctx, &vevseapi.GetFleetRequest{})
		if err != nil {
			return err //nolint:wrapcheck // keeps the gRPC status
		}

		if now.GetFleet().GetFinished() {
			return nil
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("%w: stopped before the end", errFailed)
		case <-ticker.C:
		}
	}
}

func newFleetStatus(opts *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Print the state of every station and the summary",
		Args:  cobra.NoArgs,
	}
	cmd.RunE = fleetAction(opts, func(
		ctx context.Context, client vevseapi.FleetServiceClient, _ []string,
	) error {
		now, err := client.GetFleet(ctx, &vevseapi.GetFleetRequest{})
		if err != nil {
			return err //nolint:wrapcheck // keeps the gRPC status
		}

		return opts.printProto(now.GetFleet(), statusText(now.GetFleet()))
	})

	return cmd
}

func newFleetDo(opts *options) *cobra.Command {
	var (
		stations []string
		every    bool
	)

	cmd := &cobra.Command{
		Use:   "do ACTION",
		Short: "Do one action by hand, such as unplug or car-fault",
		Long: "do does one action of a script on some stations or on all. " +
			"Their scripts go on. A later step that makes no sense, such " +
			"as unplug without a car, is skipped. A reboot ends the " +
			"session.",
		Example: "  vevse fleet do car-fault --station cp001,cp002\n" +
			"  vevse fleet do token AABBCCDD --all",
		Args: cobra.MinimumNArgs(oneFile),
	}
	cmd.Flags().StringSliceVar(&stations, flagStation, nil,
		"station identities, separated by commas")
	cmd.Flags().BoolVar(&every, flagAll, false, "every station that is up")
	cmd.MarkFlagsMutuallyExclusive(flagStation, flagAll)
	cmd.MarkFlagsOneRequired(flagStation, flagAll)

	cmd.RunE = fleetAction(opts, func(
		ctx context.Context, client vevseapi.FleetServiceClient,
		args []string,
	) error {
		if !every && strings.Join(stations, "") == "" {
			return fmt.Errorf("%w: --station is empty", errUsage)
		}

		_, err := client.DoAction(ctx, &vevseapi.DoActionRequest{
			StationIds: stations, Action: strings.Join(args, space),
		})
		if err != nil {
			return err //nolint:wrapcheck // keeps the gRPC status
		}

		return opts.fleetDone("did " + strings.Join(args, space))
	})

	return cmd
}

func newFleetSpeed(opts *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "speed N",
		Short: "Change the speed of the scripts, 1 to 10",
		Args:  cobra.ExactArgs(oneFile),
	}
	cmd.RunE = fleetAction(opts, func(
		ctx context.Context, client vevseapi.FleetServiceClient,
		args []string,
	) error {
		speed, err := strconv.ParseInt(args[speedArg], decimal, int32Bits)
		if err != nil {
			return fmt.Errorf("%w: speed %q is not a number", errUsage,
				args[speedArg])
		}

		_, err = client.SetFleetSpeed(ctx,
			&vevseapi.SetFleetSpeedRequest{Speed: int32(speed)})
		if err != nil {
			return err //nolint:wrapcheck // keeps the gRPC status
		}

		return opts.fleetDone("speed " + args[speedArg])
	})

	return cmd
}

func newFleetStop(opts *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "stop",
		Short: "Stop the fleet and print the summary",
		Args:  cobra.NoArgs,
	}
	cmd.RunE = fleetAction(opts, func(
		ctx context.Context, client vevseapi.FleetServiceClient, _ []string,
	) error {
		last, err := client.StopFleet(ctx, &vevseapi.StopFleetRequest{})
		if err != nil {
			return err //nolint:wrapcheck // keeps the gRPC status
		}

		return opts.printProto(last.GetFleet(), lastText(last.GetFleet()))
	})

	return cmd
}

func newFleetMachine(opts *options) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "machine",
		Short: "Print the load of the machine and its safe number of stations",
		Args:  cobra.NoArgs,
	}
	cmd.RunE = fleetAction(opts, func(
		ctx context.Context, client vevseapi.FleetServiceClient, _ []string,
	) error {
		now, err := client.GetMachine(ctx, &vevseapi.GetMachineRequest{})
		if err != nil {
			return err //nolint:wrapcheck // keeps the gRPC status
		}

		return opts.printProto(now, fmt.Sprintf(
			"machine: %s\nsafe number of stations: %d",
			machineText(now.GetMachine()), now.GetSafeStations()))
	})

	return cmd
}

// identityJSON is what the CSMS must know of one station.
//
//nolint:tagliatelle // the names of the .proto file
type identityJSON struct {
	StationID string `json:"station_id"`
	Card      string `json:"card"`
	Password  string `json:"basic_auth_password,omitempty"`
	Version   string `json:"ocpp_version"`
}

// readProfile reads the profile of the fleet.
func (p *planFlags) readProfile(prof *vevseapi.Profile) error {
	data, err := p.readFile(p.profile)
	if err != nil {
		return err
	}

	return parseProfile(p.profile, data, prof)
}

// checkList refuses for fleet list what the server refuses for a fleet: a
// wrong version, also when no station has it, and a wrong identity.
func (p *planFlags) checkList(plan fleet.Plan) error {
	if p.shuffle && len(plan.Versions) == noEnd {
		return fmt.Errorf("%w: --ocpp-random needs --ocpp", errUsage)
	}

	identities := plan.Identities()
	last := identities[len(identities)-lastOne] // the longest identity

	for _, version := range append(plan.Versions, last.OCPPVersion) {
		last.OCPPVersion = version

		err := checkIdentity(last)
		if err != nil {
			return err
		}
	}

	return nil
}

// checkIdentity checks the version and the identity of a station. fleet list
// uses nothing else of the profile, so the rest can wait for fleet run.
func checkIdentity(one fleet.Identity) error {
	const anything = "x"

	err := profile.Profile{
		OCPPVersion:       one.OCPPVersion,
		StationID:         one.StationID,
		CSMSURL:           "ws://localhost/",
		SecurityProfile:   profile.SecurityProfileNone,
		BasicAuthPassword: "",
		EVSEs:             firstEVSE,
		ConnectorType:     anything,
		MaxCurrentA:       defaultCurrentA,
		Phases:            profile.ThreePhases,
		DCPowerW:          noEnd,
		DCVoltageV:        noEnd,
		Vendor:            anything,
		Model:             anything,
		FirmwareVersion:   anything,
		MeterInterval:     noEnd,
		CSMSRootCA:        "",
		Certificate:       "",
		CertificateKey:    "",
		OrganizationName:  "",
		CountryName:       "",
	}.Validate()
	if err != nil {
		return fmt.Errorf("%w: %w", errUsage, err)
	}

	return nil
}

// identities returns what fleet list prints: the stations and their password.
func (p *planFlags) identities() ([]fleet.Identity, string, error) {
	var prof vevseapi.Profile

	err := p.readProfile(&prof)
	if err != nil {
		return nil, "", err
	}

	//nolint:exhaustruct_v5 // Identities needs no more
	plan := fleet.Plan{
		Profile: profile.Profile{
			OCPPVersion: profile.Version(prof.GetOcppVersion()),
			StationID:   prof.GetStationId(),
		},
		Count: int(p.count), Seed: p.seed, RandomVersions: p.shuffle,
	}

	// Only the server knows the safe number, so list prints them all.
	if p.count == safeCount {
		plan.Count = fleet.MaxCount
	}

	for _, version := range p.versions() {
		plan.Versions = append(plan.Versions, profile.Version(version))
	}

	err = p.checkList(plan)
	if err != nil {
		return nil, "", err
	}

	if p.shuffle && p.seed == noSeed {
		return nil, "", fmt.Errorf("%w: --ocpp-random needs --seed",
			errUsage)
	}

	return plan.Identities(), prof.GetBasicAuthPassword(), nil
}

func newFleetList(opts *options) *cobra.Command {
	var plan planFlags

	cmd := &cobra.Command{
		Use:   cmdList,
		Short: "Print the stations and cards that the CSMS must know",
		Long: "list prints the identity, the card and the HTTP Basic " +
			"password of each station of a fleet, before it starts. The " +
			"JSON output has the OCPP version too. --ocpp-random " +
			"needs --seed: give the same one to fleet run. list needs no " +
			"server.",
		Args: cobra.NoArgs,
	}
	plan.listFlags(cmd)
	_ = cmd.MarkFlagRequired(flagProfile) // the flag exists
	cmd.RunE = func(*cobra.Command, []string) error {
		list, text, err := plan.list()
		if err != nil {
			return err
		}

		return opts.print(strings.Join(text, "\n"), list)
	}

	return cmd
}

// listFlags adds the flags of fleet list.
func (p *planFlags) listFlags(cmd *cobra.Command) {
	p.who(cmd)
	cmd.Flags().Int32Var(&p.count, flagCount, fleet.MaxCount,
		"number of stations, at most 100; 0 lists them all")
}

// list returns what the CSMS must know of each station, for JSON and as
// text.
func (p *planFlags) list() ([]identityJSON, []string, error) {
	if p.count < safeCount || p.count > fleet.MaxCount {
		return nil, nil, fmt.Errorf("%w: --count %d is not 0 to %d",
			errUsage, p.count, fleet.MaxCount)
	}

	identities, password, err := p.identities()
	if err != nil {
		return nil, nil, err
	}

	var (
		list []identityJSON
		text []string
	)

	for _, one := range identities {
		list = append(list, identityJSON{
			StationID: one.StationID, Card: one.Card,
			Password: password, Version: string(one.OCPPVersion),
		})
		text = append(text, strings.TrimSpace(one.StationID+space+
			one.Card+space+password))
	}

	return list, text, nil
}
