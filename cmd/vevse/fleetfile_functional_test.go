//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/vevseapi"
	"github.com/spf13/cobra"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
)

const (
	argConfig  = "--config"
	argCars    = "--cars"
	bikeFile   = "bike.txt"
	insideFile = "inside.yml"
	lineEnd    = "\n"
	version16  = "1.6"
	version21  = "2.1"
	wholeFleet = `
profile:
  stationId: cp
  ocppVersion: 1.6
  csmsUrl: ws://shared/
  evses: 1
  connectorType: cType2
  maxCurrentA: 32
  vendor: evcore
  model: virtual-evse
  firmwareVersion: 0.10
  meterInterval: 30s
count: 30
ocpp: [1.6, 2.0.1, 2.1]
csms-url:
  1.6: ws://old/
  2.1: ws://new/?a=b
script:
  - plug-in
  - token
  - unplug
random:
  - 5% unplug-early
sessions: 5
ramp: 90s
speed: 10
force: true
`
)

// configFile writes a config file in a folder of its own.
func configFile(t *testing.T, text string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "fleet.yml")

	err := os.WriteFile(path, []byte(text), fileMode)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

// planOf returns the plan that the flags and their config file give.
func planOf(t *testing.T, args ...string) (*vevseapi.StartFleetRequest, error) {
	t.Helper()

	var (
		plan planFlags
		cmd  = &cobra.Command{}
	)

	plan.all(cmd, noEnd)

	err := cmd.ParseFlags(args)
	if err != nil {
		t.Fatal(err)
	}

	err = plan.loadConfig(cmd, nil)
	if err != nil {
		return nil, err
	}

	return plan.request()
}

func TestConfig_wholeFleet(t *testing.T) {
	t.Parallel()

	got, err := planOf(t, argConfig, configFile(t, wholeFleet),
		argCount, "3", argRamp, noRamp)
	if err != nil {
		t.Fatal(err)
	}

	const (
		stations, sessions, speed, amperes = 3, 5, 10, 32
		oneEVSE, interval                  = 1, 30 * time.Second
	)

	want := &vevseapi.StartFleetRequest{
		Profile: &vevseapi.Profile{
			OcppVersion: version16, StationId: "cp", CsmsUrl: "ws://shared/",
			SecurityProfile: noEnd, BasicAuthPassword: "", Evses: oneEVSE,
			ConnectorType: "cType2", MaxCurrentA: amperes,
			Phases:     noEnd,
			DcPowerW:   noEnd,
			DcVoltageV: noEnd,
			Vendor:     "evcore", Model: "virtual-evse",
			FirmwareVersion: "0.10",
			MeterInterval:   durationpb.New(interval),
			CsmsRootCa:      "", Certificate: "", CertificateKey: "",
			OrganizationName: "", CountryName: "",
		},
		Demand: &vevseapi.Demand{
			CurrentA: defaultCurrentA, Phases: defaultPhases,
		},
		// The command line wins over the file.
		Count: stations, Ramp: durationpb.New(noEnd),
		Script: fleetSteps + lineEnd, Sessions: sessions, Speed: speed,
		Random: "5% unplug-early\n", Seed: noSeed, Force: true,
		OcppVersions:   []string{version16, "2.0.1", version21},
		RandomVersions: false, Cars: nil, StationCa: nil,
		Enrolment: nil,
		CsmsUrls: map[string]string{
			version16: "ws://old/", version21: "ws://new/?a=b",
		},
	}
	if !proto.Equal(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

// The paths of the file start at its folder.
func TestConfig_paths(t *testing.T) {
	t.Parallel()

	path := configFile(t, "profile: station.json\nscript: session.txt\n"+
		"random: \"\"\nocpp: 2.1\ncsms-url: ws://all/\n")

	for name, text := range map[string]string{
		"station.json": profileJSON, "session.txt": fleetSteps,
	} {
		err := os.WriteFile(filepath.Join(filepath.Dir(path), name),
			[]byte(text), fileMode)
		if err != nil {
			t.Fatal(err)
		}
	}

	got, err := planOf(t, argConfig, path)
	if err != nil {
		t.Fatal(err)
	}

	if got.GetScript() != fleetSteps ||
		got.GetProfile().GetStationId() != stationID ||
		got.GetProfile().GetCsmsUrl() != "ws://all/" {
		t.Errorf("got %v", got)
	}
}

// A YAML alias stands for the value of its anchor.
func TestConfig_aliases(t *testing.T) {
	t.Parallel()

	got, err := planOf(t, argConfig, configFile(t, `
profile: {stationId: cp, csmsUrl: &shared ws://shared/, evses: 1}
count: &some 3
sessions: *some
csms-url: {1.6: *shared, 2.1: ws://new/}
script: [plug-in, unplug]
random: [5% reboot]
`))
	if err != nil {
		t.Fatal(err)
	}

	const some = 3

	want := map[string]string{version16: "ws://shared/", version21: "ws://new/"}
	if got.GetSessions() != some || !maps.Equal(got.GetCsmsUrls(), want) {
		t.Errorf("got %v", got)
	}
}

func TestConfig_wrong(t *testing.T) {
	t.Parallel()

	for name, text := range map[string]string{
		"no YAML":          "count: [",
		"unknown option":   "stations: 3",
		"config in config": "config: other.yml",
		"no number":        "count: many",
		"map of versions":  "ocpp: {a: b}",
		"list of lists":    "ocpp: [[1.6]]",
		"nested script":    "script: [[plug-in]]",
		"nested profile":   "profile: {evses: [1]}",
		"profile field":    "profile: {name: cp}",
		"nested address":   "csms-url: {1.6: [ws://a/]}",
		"two addresses": "profile: {stationId: cp}\n" +
			`csms-url: {1.6: "ws://a/,2.1=ws://b/"}`,
		"script step": "profile: {stationId: cp}\nscript: [dance]",
	} {
		_, err := planOf(t, argConfig, configFile(t, text))
		if !errors.Is(err, errUsage) {
			t.Errorf("%s: got %v, want errUsage", name, err)
		}
	}

	_, err := planOf(t, argConfig, "missing.yml")
	if !errors.Is(err, errUsage) {
		t.Errorf("missing file: got %v, want errUsage", err)
	}
}

const twoCars = `
- name: van
  share: 75%
  script: [plug-in, token, unplug]
- name: bike
  share: 25%
  script: bike.txt
`

// carsOfTwo is what the cars of twoCars come to.
const carsOfTwo = "van 75 plug-in/token/unplug/, bike 25 plug-in/token/unplug, "

func textOf(cars []*vevseapi.Car) string {
	var text strings.Builder

	for _, car := range cars {
		_, _ = fmt.Fprintf(&text, "%s %d %s, ", car.GetName(),
			car.GetSharePercent(),
			strings.ReplaceAll(car.GetScript(), lineEnd, "/"))
	}

	return text.String()
}

// The cars can be in the config file or in a file of their own.
func TestConfig_cars(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	path := func(name string) string { return filepath.Join(folder, name) }

	const prof = "profile: station.json\n"

	for name, text := range map[string]string{
		"station.json": profileJSON, bikeFile: fleetSteps,
		"cars.yml": twoCars, "path.yml": prof + "cars: cars.yml\n",
		insideFile: prof + "cars:" +
			strings.ReplaceAll(twoCars, lineEnd, "\n  "),
		"script.yml": prof + "script: [plug-in]\n",
	} {
		err := os.WriteFile(path(name), []byte(text), fileMode)
		if err != nil {
			t.Fatal(err)
		}
	}

	wantPlan(t, "in the config", carsOfTwo, "", argConfig, path(insideFile))
	wantPlan(t, "path", carsOfTwo, "", argConfig, path("path.yml"))
	wantPlan(t, "flag", carsOfTwo, "", argConfig, path("script.yml"),
		argCars, path("cars.yml"))
	wantPlan(t, "script over cars", "", fleetSteps, argConfig,
		path(insideFile), argScript, path(bikeFile))
}

// Cars can share a script file through a YAML alias.
func TestConfig_carsWithOneScript(t *testing.T) {
	t.Parallel()

	path := configFile(t, "profile: {stationId: cp}\ncars:\n"+
		"- {name: a, share: 50%, script: &same "+bikeFile+"}\n"+
		"- {name: b, share: 50%, script: *same}\n")

	err := os.WriteFile(filepath.Join(filepath.Dir(path), bikeFile),
		[]byte(fleetSteps), fileMode)
	if err != nil {
		t.Fatal(err)
	}

	wantPlan(t, "alias", "a 50 plug-in/token/unplug, "+
		"b 50 plug-in/token/unplug, ", "", argConfig, path)
}

// An alias in the cars can have its anchor anywhere in the file.
func TestConfig_carsWithOuterAlias(t *testing.T) {
	t.Parallel()

	wantPlan(t, "outer alias", "cp 100 plug-in/token/unplug/, ", "", argConfig,
		configFile(t, "profile: {stationId: &id cp}\ncars:\n"+
			"- {name: *id, share: 100%, script: [plug-in, token, unplug]}\n"))

	_, err := planOf(t, argConfig, configFile(t, "profile: {stationId: cp}\n"+
		"cars: &all [*all]\n"))
	if err == nil {
		t.Error("a list of cars that holds itself is accepted")
	}
}

// The cars that the rig and the README offer are right.
func TestCars_ofTheRig(t *testing.T) {
	t.Parallel()

	const cars, all = 4, 100

	got, err := planOf(t, argProfile, fleetProfile(t), argCars,
		"../../rig/cars.yml")
	if err != nil {
		t.Fatal(err)
	}

	var sum int32
	for _, car := range got.GetCars() {
		sum += car.GetSharePercent()
	}

	if len(got.GetCars()) != cars || sum != all {
		t.Errorf("%d cars with shares of %d%%", len(got.GetCars()), sum)
	}
}

func TestExamples(t *testing.T) {
	t.Parallel()

	const stations, versions = 3, 3

	got, err := planOf(t, argConfig, "../../examples/fleet.yml")
	if err != nil {
		t.Fatal(err)
	}

	if got.GetCount() != stations || len(got.GetOcppVersions()) != versions {
		t.Errorf("got %d stations of %q", got.GetCount(), got.GetOcppVersions())
	}

	var prof vevseapi.Profile

	err = readProfile("../../examples/station.json", &prof)
	if err != nil || prof.GetStationId() != stationID {
		t.Errorf("got station %q, %v", prof.GetStationId(), err)
	}
}

// wantPlan checks the cars and the script that the flags give.
func wantPlan(t *testing.T, name, cars, script string, args ...string) {
	t.Helper()

	got, err := planOf(t, args...)
	if err != nil {
		t.Errorf("%s: %v", name, err)

		return
	}

	if text := textOf(got.GetCars()); text != cars ||
		got.GetScript() != script {
		t.Errorf("%s: cars %q, script %q", name, text, got.GetScript())
	}
}

func TestConfig_wrongCars(t *testing.T) {
	t.Parallel()

	for name, text := range map[string]string{
		"no car":         "[]",
		"no percent":     "[{name: a, share: 100, script: [plug-in]}]",
		"no number":      "[{name: a, share: all%, script: [plug-in]}]",
		"unknown field":  "[{name: a, share: 100%, speed: 3}]",
		"wrong step":     "[{name: a, share: 100%, script: [dance]}]",
		"nested step":    "[{name: a, share: 100%, script: [[plug-in]]}]",
		"missing script": "[{name: a, share: 100%, script: no.txt}]",
		"no list":        "{name: a}",
	} {
		_, err := planOf(t, argConfig, configFile(t,
			"profile: {stationId: cp}\ncars: "+text))
		if !errors.Is(err, errUsage) {
			t.Errorf("%s: got %v, want errUsage", name, err)
		}
	}
}

// fleet list takes the file of fleet run. The profile of the file is enough,
// although the command needs one.
func TestFleetList_config(t *testing.T) {
	t.Parallel()

	got := runCLI(t, cmdFleet, cmdList, "-f", configFile(t, wholeFleet),
		argCount, "2", argOutput, outputJSON)

	const want = `[{"station_id":"cp001","card":"EC000001",` +
		`"ocpp_version":"1.6"},{"station_id":"cp002","card":"EC000002",` +
		`"ocpp_version":"2.0.1"}]` + "\n"

	if got.code != exitOK || got.stdout != want {
		t.Errorf(gotResult, got)
	}
}
