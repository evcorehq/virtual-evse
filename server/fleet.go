// SPDX-License-Identifier: MIT

package server

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/evcorehq/virtual-evse/chance"
	"github.com/evcorehq/virtual-evse/fleet"
	"github.com/evcorehq/virtual-evse/internal/control"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/script"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"
)

const (
	// launchLimit bounds the start of one station of a fleet.
	launchLimit = 5 * time.Minute
	// stopLimit bounds the stop of a fleet, also when the client has gone.
	stopLimit = 2 * time.Minute
	// folderForm names the folder of a fleet by its start, so that each
	// fleet has new stations.
	folderForm  = "fleet-20060102-150405"
	unsetSpeed  = 0
	unsetSeed   = 0
	noCars      = 0
	firstSeed   = 1
	seeds       = 1_000_000
	normalSpeed = 1
)

var (
	errNoFleet   = status.Error(codes.NotFound, "no fleet runs")
	errFleetRuns = status.Error(codes.AlreadyExists, "a fleet runs already")
)

// fleetRun is a fleet that runs.
type fleetRun struct {
	fleet      *fleet.Fleet
	stationIDs []string
	cancel     context.CancelFunc
	done       chan struct{} // closed when Fleet.Run has returned
}

// end ends the scripts of the fleet and waits for them. A nil fleetRun has
// none.
func (r *fleetRun) end() {
	if r == nil {
		return
	}

	r.cancel()
	<-r.done
}

// StartFleet checks the plan and starts the fleet.
func (s *Server) StartFleet(
	ctx context.Context,
	req *vevseapi.StartFleetRequest,
) (*vevseapi.StartFleetResponse, error) {
	_, err := s.currentFleet()
	if err == nil {
		return nil, errFleetRuns //nolint:wrapcheck // the status
	}

	plan, operator, err := enrolmentOf(req)
	if err != nil {
		return nil, statusOf(err)
	}

	plan.Count, err = s.limit(ctx, req)
	if err != nil {
		return nil, err
	}

	setup := Setup{
		Profile: plan.Profile,
		Demand:  plan.Demand,
		Folder:  time.Now().UTC().Format(folderForm),
		Relay:   true,
	}

	group, err := fleet.New(fleet.Config{
		Plan: plan,
		Launch: func(
			ctx context.Context,
			prof profile.Profile,
		) (fleet.Station, error) {
			ctx, cancel := context.WithTimeout(ctx, launchLimit)
			defer cancel()

			one := setup
			one.Profile = prof

			return s.launch(ctx, one, true)
		},
		Operator: operator,
		Machine:  s.machine,
		Stop:     s.stopMember,
	})
	if err != nil {
		return nil, statusOf(err)
	}

	// The backend checks the rest, such as the CSMS address, before any
	// station starts.
	err = s.checkStations(setup, plan)
	if err != nil {
		return nil, statusOf(err)
	}

	err = s.runFleet(context.WithoutCancel(ctx), group)
	if err != nil {
		return nil, err
	}

	return &vevseapi.StartFleetResponse{}, nil
}

// checkStations builds each station of the fleet and starts none.
func (s *Server) checkStations(setup Setup, plan fleet.Plan) error {
	for _, identity := range plan.Identities() {
		prof, err := plan.WithCertificate(plan.ProfileOf(identity))
		if err != nil {
			return err //nolint:wrapcheck // it names the CA
		}

		setup.Profile = prof

		_, err = s.newStation(setup)
		if err != nil {
			return err
		}
	}

	return nil
}

// runFleet records the fleet and runs it, unless another one runs.
func (s *Server) runFleet(ctx context.Context, group *fleet.Fleet) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.fleet != nil {
		return errFleetRuns //nolint:wrapcheck // the status
	}

	ctx, cancel := context.WithCancel(ctx)
	run := &fleetRun{
		fleet: group, stationIDs: nil, cancel: cancel,
		done: make(chan struct{}),
	}

	for _, member := range group.Status().Stations {
		run.stationIDs = append(run.stationIDs, member.StationID)
	}

	s.fleet = run

	go func() {
		defer close(run.done)

		group.Run(ctx)
	}()

	return nil
}

// GetFleet returns the state of the fleet.
func (s *Server) GetFleet(
	context.Context,
	*vevseapi.GetFleetRequest,
) (*vevseapi.GetFleetResponse, error) {
	run, err := s.currentFleet()
	if err != nil {
		return nil, err
	}

	return &vevseapi.GetFleetResponse{Fleet: fleetOf(run.fleet)}, nil
}

// DoAction does one action by hand on stations of the fleet.
func (s *Server) DoAction(
	ctx context.Context,
	req *vevseapi.DoActionRequest,
) (*vevseapi.DoActionResponse, error) {
	run, err := s.currentFleet()
	if err != nil {
		return nil, err
	}

	step, err := script.ParseStep(req.GetAction())
	if err != nil {
		return nil, statusOf(err)
	}

	err = run.fleet.Do(ctx, step, req.GetStationIds()...)
	if err != nil {
		return nil, statusOf(err)
	}

	return &vevseapi.DoActionResponse{}, nil
}

// SetFleetSpeed changes the speed of the scripts.
func (s *Server) SetFleetSpeed(
	_ context.Context,
	req *vevseapi.SetFleetSpeedRequest,
) (*vevseapi.SetFleetSpeedResponse, error) {
	run, err := s.currentFleet()
	if err != nil {
		return nil, err
	}

	err = run.fleet.SetSpeed(int(req.GetSpeed()))
	if err != nil {
		return nil, statusOf(err)
	}

	return &vevseapi.SetFleetSpeedResponse{}, nil
}

// StopFleet stops the scripts and the stations of the fleet. It goes on
// when the client goes away. After an error the server still knows the fleet,
// so that a client can try again.
func (s *Server) StopFleet(
	ctx context.Context,
	_ *vevseapi.StopFleetRequest,
) (*vevseapi.StopFleetResponse, error) {
	run, err := s.currentFleet()
	if err != nil {
		return nil, err
	}

	run.end()

	last := fleetOf(run.fleet)

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopLimit)
	defer cancel()

	members, isCurrent := s.takeStations(run, run.stationIDs)
	if !isCurrent { // another call stopped it
		return nil, errNoFleet //nolint:wrapcheck // the status
	}

	err = s.stopEach(ctx, members)
	if err != nil {
		return nil, err
	}

	err = s.awaitReboots(ctx, members)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	if s.fleet == run {
		s.fleet = nil
	}
	s.mu.Unlock()

	return &vevseapi.StopFleetResponse{Fleet: last}, nil
}

// awaitReboots waits for the stations that stopEach left to their reboot,
// which stops them. The next fleet can need their identities.
func (s *Server) awaitReboots(
	ctx context.Context, members map[string]*entry,
) error {
	for stationID, found := range members {
		s.mu.Lock()
		rebooted := found.rebooted
		s.mu.Unlock()

		if rebooted == nil {
			continue
		}

		select {
		case <-rebooted:
		case <-ctx.Done():
			return statusOf(ctx.Err())
		}

		if s.stillRuns(stationID, found) {
			return status.Errorf(codes.Internal,
				"station %s did not stop after its reboot", stationID)
		}
	}

	return nil
}

// stillRuns tells whether a reboot failed and left a station that runs.
// Another stop can have removed it since.
func (s *Server) stillRuns(stationID string, found *entry) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return found.isLeft && s.stations[stationID] == found
}

func (s *Server) currentFleet() (*fleetRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.fleet == nil {
		return nil, errNoFleet //nolint:wrapcheck // the status
	}

	return s.fleet, nil
}

// takeStations returns the named stations of the fleet, or false when it does
// not run any more: the next one can have the same identities. A client can
// have started a station with such an identity before the fleet. That one is
// not taken either.
func (s *Server) takeStations(
	run *fleetRun, stationIDs []string,
) (map[string]*entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.fleet != run {
		return nil, false
	}

	taken := map[string]*entry{}

	for _, stationID := range stationIDs {
		found, ok := s.stations[stationID]
		if ok && found.inFleet {
			taken[stationID] = found
		}
	}

	return taken, true
}

// enrolmentOf returns the plan, and who enrols its stations, or nil.
//
//nolint:ireturn // the fleet asks for the interface
func enrolmentOf(
	req *vevseapi.StartFleetRequest,
) (fleet.Plan, fleet.Operator, error) {
	plan, err := planOf(req)
	if err != nil || req.GetEnrolment() == nil {
		return plan, nil, err
	}

	plan.Enrolment = &fleet.Enrolment{
		CSMSURL: req.GetEnrolment().GetCsmsUrl(),
	}

	adapter, err := control.New(req.GetEnrolment().GetAdapterUrl())
	if err != nil {
		return plan, nil, fmt.Errorf("%w: %w", fleet.ErrInvalidPlan, err)
	}

	return plan, adapter, nil
}

func planOf(req *vevseapi.StartFleetRequest) (fleet.Plan, error) {
	speed := int(req.GetSpeed())
	if speed == unsetSpeed {
		speed = normalSpeed
	}

	plan := fleet.Plan{
		Profile: profileOf(req.GetProfile()), StationCA: nil,
		Enrolment: nil,
		Versions:  versionsOf(req), RandomVersions: req.GetRandomVersions(),
		CSMSURLs: csmsURLsOf(req),
		Count:    int(req.GetCount()),
		Script:   nil, Cars: nil,
		Demand:   demandOf(req.GetDemand()),
		Sessions: int(req.GetSessions()),
		Ramp:     req.GetRamp().AsDuration(),
		Speed:    speed,
		Random:   nil,
		Seed:     unsetSeed,
	}

	if req.GetRandom() != "" || plan.RandomVersions ||
		len(req.GetCars()) > noCars {
		plan.Seed = seedOf(req)
	}

	err := readPlan(&plan, req)

	return plan, err
}

// readPlan reads the texts of a plan.
func readPlan(plan *fleet.Plan, req *vevseapi.StartFleetRequest) error {
	var err error

	if authority := req.GetStationCa(); authority != nil {
		plan.StationCA, err = fleet.ParseStationCA(
			authority.GetCertificate(), authority.GetKey())
		if err != nil {
			return err //nolint:wrapcheck // it names the CA
		}
	}

	plan.Script, err = scriptOf(req)
	if err != nil {
		return err
	}

	plan.Cars, err = carsOf(req)
	if err != nil || req.GetRandom() == "" {
		return err
	}

	plan.Random, err = chance.Parse(strings.NewReader(req.GetRandom()))

	return err //nolint:wrapcheck // it names the line
}

// scriptOf returns the script, or none for a fleet that is idle or has cars.
func scriptOf(req *vevseapi.StartFleetRequest) (script.Script, error) {
	if req.GetScript() == "" {
		return nil, nil
	}

	//nolint:wrapcheck // it names the line
	return script.Parse(strings.NewReader(req.GetScript()))
}

func carsOf(req *vevseapi.StartFleetRequest) ([]fleet.Car, error) {
	cars := make([]fleet.Car, len(req.GetCars()))

	for index, car := range req.GetCars() {
		steps, err := script.Parse(strings.NewReader(car.GetScript()))
		if err != nil {
			return nil, fmt.Errorf("car %q: %w", car.GetName(), err)
		}

		cars[index] = fleet.Car{
			Name: car.GetName(), Share: int(car.GetSharePercent()),
			Script: steps,
		}
	}

	return cars, nil
}

func versionsOf(req *vevseapi.StartFleetRequest) []profile.Version {
	names := req.GetOcppVersions()
	versions := make([]profile.Version, len(names))

	for index, name := range names {
		versions[index] = profile.Version(name)
	}

	return versions
}

func csmsURLsOf(req *vevseapi.StartFleetRequest) map[profile.Version]string {
	csmsURLs := map[profile.Version]string{}

	for version, csmsURL := range req.GetCsmsUrls() {
		csmsURLs[profile.Version(version)] = csmsURL
	}

	return csmsURLs
}

// seedOf returns the seed, or a new one when there is none. A new one is
// short, since a person types it to repeat a run.
func seedOf(req *vevseapi.StartFleetRequest) uint64 {
	if req.GetSeed() != unsetSeed {
		return req.GetSeed()
	}

	//nolint:gosec // it only has to differ between runs
	return firstSeed + rand.Uint64N(seeds)
}

func fleetOf(group *fleet.Fleet) *vevseapi.Fleet {
	now := group.Status()
	state := &vevseapi.Fleet{
		Started:  stampOf(now.Started),
		Finished: now.Finished,
		Speed:    number(now.Speed),
		Sessions: number(now.Sessions),
		Seed:     now.Seed,
		Machine:  machineOf(now.Machine),
		Stations: nil, Answers: nil, Log: nil, Cars: nil,
	}

	for _, member := range now.Stations {
		state.Stations = append(state.Stations, &vevseapi.FleetStation{
			StationId: member.StationID,
			Card:      member.Card,
			State:     string(member.State),
			Step:      member.Step,
			Session:   number(member.Session),
			Completed: number(member.Completed),
			Failed:    number(member.Failed),
			Ended:     number(member.Ended),
			Error:     member.Error,

			OcppVersion: string(member.OCPPVersion),
			Car:         member.Car,
		})
	}

	for _, answers := range now.Answers {
		state.Answers = append(state.Answers, &vevseapi.FleetAnswers{
			Action:  answers.Action,
			Count:   int64(answers.Count),
			Refused: int64(answers.Refused),
			Average: durationpb.New(answers.Average()),
			Longest: durationpb.New(answers.Longest),

			OcppVersion: string(answers.OCPPVersion),
		})
	}

	for _, car := range now.Cars {
		state.Cars = append(state.Cars, &vevseapi.FleetCar{
			Name:      car.Name,
			Completed: number(car.Completed),
			Failed:    number(car.Failed),
			Ended:     number(car.Ended),
		})
	}

	for _, line := range now.Log {
		state.Log = append(state.Log, &vevseapi.FleetEntry{
			Time:      stampOf(line.Time),
			StationId: line.StationID,
			Text:      line.Text,
		})
	}

	return state
}

// number returns a count as the API has it.
func number(count int) int32 {
	return int32(min(count, math.MaxInt32)) //nolint:gosec // bounded
}
