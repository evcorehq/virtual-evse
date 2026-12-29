//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/vevseapi"
	"github.com/spf13/cobra"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
)

const (
	argConfig  = "--config"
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
			Vendor: "evcore", Model: "virtual-evse",
			FirmwareVersion: "0.10",
			MeterInterval:   durationpb.New(interval),
		},
		Demand: &vevseapi.Demand{
			CurrentA: defaultCurrentA, Phases: defaultPhases,
		},
		// The command line wins over the file.
		Count: stations, Ramp: durationpb.New(noEnd),
		Script: fleetSteps + "\n", Sessions: sessions, Speed: speed,
		Random: "5% unplug-early\n", Seed: noSeed, Force: true,
		OcppVersions:   []string{version16, "2.0.1", version21},
		RandomVersions: false,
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
		"script step":      "profile: {stationId: cp}\nscript: [dance]",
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
		t.Errorf("got %+v", got)
	}
}
