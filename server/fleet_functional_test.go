//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package server_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/internal/testutil"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/server"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"
)

const (
	fleetScript   = "plug-in\ntoken\nunplug"
	twoStations   = 2
	threeStations = 3
	version201    = "2.0.1"
	version21     = "2.1"
	charging      = "charging"
	first         = 0
	fast          = 5
	tooFast       = 11
	dance         = "dance"
	van           = "van"
)

func fleetPlan() *vevseapi.StartFleetRequest {
	prof := testProfile()
	prof.StationId = "cp"
	prof.Evses = one

	return &vevseapi.StartFleetRequest{
		StationCa: nil,
		Enrolment: nil,
		Profile:   prof, Demand: testDemand(), Count: twoStations,
		Script: fleetScript, Sessions: one, Ramp: durationpb.New(none),
		Speed: none, Random: "", Seed: none, Force: true,
		OcppVersions: nil, RandomVersions: false, CsmsUrls: nil, Cars: nil,
	}
}

// startFleet starts a fleet and boots its stations.
func startFleet(
	t *testing.T,
	client vevseapi.FleetServiceClient,
	stations *testutil.Stations,
) {
	t.Helper()
	startPlan(t, client, stations, fleetPlan())
}

// startPlan starts the fleet of a plan and boots its two stations.
func startPlan(
	t *testing.T,
	client vevseapi.FleetServiceClient,
	stations *testutil.Stations,
	req *vevseapi.StartFleetRequest,
) {
	t.Helper()

	_, err := client.StartFleet(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()

	for _, station := range []string{stationID, secondID} {
		err = stations.Boot(ctx, station)
		if err != nil {
			t.Fatal(err)
		}
	}
}

// awaitFleet polls the fleet until reached says yes.
func awaitFleet(
	t *testing.T,
	client vevseapi.FleetServiceClient,
	reached func(*vevseapi.Fleet) bool,
) {
	t.Helper()

	var last *vevseapi.Fleet

	for deadline := time.Now().Add(waitLimit); time.Now().Before(deadline); {
		now, err := client.GetFleet(t.Context(), &vevseapi.GetFleetRequest{})
		if err != nil {
			t.Fatal(err)
		}

		last = now.GetFleet()
		if reached(last) {
			return
		}

		time.Sleep(pushEvery)
	}

	t.Fatalf("the fleet stays at %v", last)
}

func allCharging(state *vevseapi.Fleet) bool {
	for _, member := range state.GetStations() {
		if member.GetState() != charging {
			return false
		}
	}

	return true
}

func TestFleet(t *testing.T) {
	t.Parallel()

	conn, stations, _ := dial(t)
	client := vevseapi.NewFleetServiceClient(conn)

	startFleet(t, client, stations)
	awaitFleet(t, client, allCharging)

	_, err := client.StartFleet(t.Context(), fleetPlan())
	if codeOf(err) != codes.AlreadyExists {
		t.Errorf("second fleet: %v, want AlreadyExists", err)
	}

	for _, station := range []string{stationID, secondID} {
		err = stations.Transaction(station)
		if err != nil {
			t.Fatal(err)
		}
	}

	awaitFleet(t, client, (*vevseapi.Fleet).GetFinished)

	last, err := client.StopFleet(t.Context(), &vevseapi.StopFleetRequest{})
	if err != nil {
		t.Fatal(err)
	}

	checkLast(t, last.GetFleet())

	if got := len(stations.Runtime.Stopped()); got != twoStations {
		t.Errorf("%d stations stopped, want 2", got)
	}

	_, err = client.GetFleet(t.Context(), &vevseapi.GetFleetRequest{})
	if codeOf(err) != codes.NotFound {
		t.Errorf("after the stop: %v, want NotFound", err)
	}
}

func checkLast(t *testing.T, last *vevseapi.Fleet) {
	t.Helper()

	member := last.GetStations()[first]
	if member.GetCompleted() != one || member.GetCard() != "EC000001" {
		t.Errorf("station %v", member)
	}

	const answerTime = 250 * time.Millisecond

	boot := last.GetAnswers()[first]
	if boot.GetCount() != twoStations ||
		boot.GetAverage().AsDuration() != answerTime {
		t.Errorf("answers %v", boot)
	}
}

// A fleet leaves a station alone that a client started before, also when
// their identities are the same.
func TestStopFleet_keepsOtherStations(t *testing.T) {
	t.Parallel()

	conn, stations, _ := dial(t)
	client := vevseapi.NewFleetServiceClient(conn)
	single := vevseapi.NewStationServiceClient(conn)

	start(t, single)

	_, err := client.StartFleet(t.Context(), fleetPlan())
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()

	err = stations.Boot(ctx, secondID)
	if err != nil {
		t.Fatal(err)
	}

	awaitFleet(t, client, func(state *vevseapi.Fleet) bool {
		return state.GetStations()[first].GetState() == "failed" &&
			state.GetStations()[one].GetState() == charging
	})

	_, err = client.StopFleet(t.Context(), &vevseapi.StopFleetRequest{})
	if err != nil {
		t.Fatal(err)
	}

	_, err = single.PlugIn(t.Context(), &vevseapi.PlugInRequest{
		StationId: stationID, Evse: evse1,
	})
	if err != nil {
		t.Errorf("the station of the client: %v", err)
	}
}

func TestDoAction(t *testing.T) {
	t.Parallel()

	conn, stations, _ := dial(t)
	client := vevseapi.NewFleetServiceClient(conn)

	startFleet(t, client, stations)
	awaitFleet(t, client, allCharging)

	for name, test := range map[string]struct {
		action  string
		station string
		want    codes.Code
	}{
		"action":          {"car-fault", stationID, codes.OK},
		"unknown action":  {dance, stationID, codes.InvalidArgument},
		"wait":            {"wait 1s", stationID, codes.InvalidArgument},
		"unknown station": {unplugCall, "cp009", codes.NotFound},
	} {
		_, err := client.DoAction(t.Context(), &vevseapi.DoActionRequest{
			StationIds: []string{test.station}, Action: test.action,
		})
		if codeOf(err) != test.want {
			t.Errorf("%s: got %v, want %s", name, err, test.want)
		}
	}
}

func TestSetFleetSpeed(t *testing.T) {
	t.Parallel()

	conn, stations, srv := dial(t)
	client := vevseapi.NewFleetServiceClient(conn)

	startFleet(t, client, stations)

	_, err := client.SetFleetSpeed(t.Context(),
		&vevseapi.SetFleetSpeedRequest{Speed: fast})
	if err != nil {
		t.Fatal(err)
	}

	_, err = client.SetFleetSpeed(t.Context(),
		&vevseapi.SetFleetSpeedRequest{Speed: tooFast})
	if codeOf(err) != codes.InvalidArgument {
		t.Errorf("speed 11: %v, want InvalidArgument", err)
	}

	awaitFleet(t, client, func(state *vevseapi.Fleet) bool {
		return state.GetSpeed() == fast && allCharging(state)
	})

	// StopAll ends a fleet that runs.
	err = srv.StopAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if got := len(stations.Runtime.Stopped()); got != twoStations {
		t.Errorf("%d stations stopped, want 2", got)
	}
}

func TestStartFleet_choosesASeed(t *testing.T) {
	t.Parallel()

	const chosen = 7

	if got := seedOf(t, chosen); got != chosen {
		t.Errorf("seed %d, want the chosen one", got)
	}

	if got := seedOf(t, none); got == none {
		t.Error("no seed was chosen")
	}
}

// seedOf starts a fleet with random events and returns the seed it has.
func seedOf(t *testing.T, seed uint64) uint64 {
	t.Helper()

	conn, _, _ := dial(t)
	client := vevseapi.NewFleetServiceClient(conn)

	req := fleetPlan()
	req.Random = "5% reboot"
	req.Seed = seed

	_, err := client.StartFleet(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}

	now, err := client.GetFleet(t.Context(), &vevseapi.GetFleetRequest{})
	if err != nil {
		t.Fatal(err)
	}

	return now.GetFleet().GetSeed()
}

func oneCar(text string) []*vevseapi.Car {
	const share = 100

	return []*vevseapi.Car{{Name: van, SharePercent: share, Script: text}}
}

// The API shows the car of a station, and the counts of each car.
func TestStartFleet_cars(t *testing.T) {
	t.Parallel()

	conn, stations, _ := dial(t)
	client := vevseapi.NewFleetServiceClient(conn)

	req := fleetPlan()
	req.Script, req.Cars = "", oneCar(fleetScript)

	startPlan(t, client, stations, req)
	awaitFleet(t, client, allCharging)

	now, err := client.GetFleet(t.Context(), &vevseapi.GetFleetRequest{})
	if err != nil {
		t.Fatal(err)
	}

	state := now.GetFleet()

	if got := state.GetStations()[first].GetCar(); got != van {
		t.Errorf("car = %q", got)
	}

	if len(state.GetCars()) != one ||
		state.GetCars()[first].GetName() != van {
		t.Errorf("cars = %v", state.GetCars())
	}

	if state.GetSeed() == none {
		t.Error("the draw of the cars has no seed")
	}
}

func TestStartFleet_versions(t *testing.T) {
	t.Parallel()

	conn, _, _ := dial(t)
	client := vevseapi.NewFleetServiceClient(conn)

	req := fleetPlan()
	req.OcppVersions = []string{version21, version201}

	_, err := client.StartFleet(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}

	now, err := client.GetFleet(t.Context(), &vevseapi.GetFleetRequest{})
	if err != nil {
		t.Fatal(err)
	}

	for index, member := range now.GetFleet().GetStations() {
		if member.GetOcppVersion() != req.GetOcppVersions()[index] {
			t.Errorf("%s speaks %s", member.GetStationId(),
				member.GetOcppVersion())
		}
	}

	if now.GetFleet().GetSeed() != none {
		t.Error("a sequence has a seed")
	}
}

// The backend checks the CSMS address of each version before any station
// starts.
func TestStartFleet_checksEachAddress(t *testing.T) {
	t.Parallel()

	const own, wrongAddress = "ws://new/", "ws://refused/"

	var checked []string

	srv, err := server.New(server.Config{NewStation: func(
		setup server.Setup,
	) (server.Station, error) {
		checked = append(checked, setup.Profile.CSMSURL)
		if setup.Profile.CSMSURL == wrongAddress {
			return nil, profile.ErrInvalidProfile
		}

		return &remote{Station: nil, err: nil, stop: nil}, nil
	}, Machine: nil})
	if err != nil {
		t.Fatal(err)
	}

	req := fleetPlan()
	req.OcppVersions = []string{"1.6", version201, version21}
	req.Count = threeStations
	req.CsmsUrls = map[string]string{version201: own, version21: wrongAddress}

	_, err = srv.StartFleet(t.Context(), req)
	if status.Code(err) != codes.InvalidArgument {
		t.Errorf("got %v, want InvalidArgument", err)
	}

	want := []string{req.GetProfile().GetCsmsUrl(), own, wrongAddress}
	if !slices.Equal(checked, want) {
		t.Errorf("checked %v, want %v", checked, want)
	}
}

func TestStartFleet_invalid(t *testing.T) {
	t.Parallel()

	conn, _, _ := dial(t)
	client := vevseapi.NewFleetServiceClient(conn)

	for name, change := range map[string]func(*vevseapi.StartFleetRequest){
		"count":  func(r *vevseapi.StartFleetRequest) { r.Count = -one },
		"script": func(r *vevseapi.StartFleetRequest) { r.Script = dance },
		"random": func(r *vevseapi.StartFleetRequest) { r.Random = dance },
		"version": func(r *vevseapi.StartFleetRequest) {
			r.OcppVersions = []string{dance}
		},
		"script of a car": func(r *vevseapi.StartFleetRequest) {
			r.Script, r.Cars = "", oneCar(dance)
		},
		"cars and script": func(r *vevseapi.StartFleetRequest) {
			r.Cars = oneCar(fleetScript)
		},
		demandCall: func(r *vevseapi.StartFleetRequest) { r.Demand = nil },
		"station CA": func(r *vevseapi.StartFleetRequest) {
			r.StationCa = new(vevseapi.StationCA)
		},
		"adapter without an address": func(r *vevseapi.StartFleetRequest) {
			r.Enrolment = new(vevseapi.Enrolment)
		},
		"enrolment without profile 3": func(r *vevseapi.StartFleetRequest) {
			r.Enrolment = &vevseapi.Enrolment{
				AdapterUrl: "http://localhost:8100", CsmsUrl: "",
			}
		},
	} {
		req := fleetPlan()
		change(req)

		_, err := client.StartFleet(t.Context(), req)
		if codeOf(err) != codes.InvalidArgument {
			t.Errorf("%s: got %v, want InvalidArgument", name, err)
		}
	}
}
