//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/internal/testutil"
)

const (
	cmdFleet    = "fleet"
	errorAndRun = "%v: %+v"
	gotResult   = "got %+v"
	argOCPP     = "--ocpp"
	argCSMS     = "--csms-url"
	cmdStatus   = "status"
	cmdStop     = "stop"
	argCount    = "--count"
	argScript   = "--script"
	argRamp     = "--ramp"
	countOne    = "1"
	cmdDo       = "do"
	cmdList     = "list"
	noRamp      = "0s"
	poll        = 10 * time.Millisecond
	waitLimit   = 10 * time.Second
	fleetSteps  = "plug-in\ntoken\nunplug"
)

// fleetProfile writes the profile of a fleet, whose stations are cp001 and
// so on.
func fleetProfile(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "fleet.json")

	err := os.WriteFile(path, []byte(
		strings.Replace(profileJSON, stationID, "cp", countOneTime)),
		fileMode)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

const countOneTime = 1

func bootStation(t *testing.T, stations *testutil.Stations) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()

	err := stations.Boot(ctx, stationID)
	if err != nil {
		t.Fatal(err)
	}
}

// awaitStatus polls vevse fleet status until its output holds text.
func awaitStatus(t *testing.T, addr, text string) {
	t.Helper()

	var got result

	for deadline := time.Now().Add(waitLimit); time.Now().Before(deadline); {
		got = runCLI(t, argServer, addr, cmdFleet, cmdStatus)
		if strings.Contains(got.stdout, text) {
			return
		}

		time.Sleep(poll)
	}

	t.Fatalf("no %q in the status: %+v", text, got)
}

func TestFleetRun(t *testing.T) {
	t.Parallel()

	addr, stations := serveStations(t)
	script, prof := scriptFile(t, fleetSteps), fleetProfile(t)
	done := make(chan result)

	go func() {
		done <- runCLI(t, argServer, addr, cmdFleet, cmdRun,
			argProfile, prof, argCount, countOne, argScript, script,
			argRamp, noRamp)
	}()

	bootStation(t, stations)
	awaitStatus(t, addr, "charging")

	err := stations.Transaction(stationID)
	if err != nil {
		t.Fatal(err)
	}

	got := <-done
	if got.code != exitOK ||
		!strings.Contains(got.stdout, "sessions: 1 completed, 0 failed") ||
		!strings.Contains(got.stdout, "StopTransaction") {
		t.Errorf(gotResult, got)
	}
}

// The summary counts the sessions of each car.
func TestFleetRun_cars(t *testing.T) {
	t.Parallel()

	addr, stations := serveStations(t)
	cars := scriptFile(t, "[{name: van, share: 100%, "+
		"script: [demand 10 1, plug-in, token, unplug]}]")
	done := make(chan result)

	go func() {
		done <- runCLI(t, argServer, addr, cmdFleet, cmdRun,
			argProfile, fleetProfile(t), argCount, countOne, argCars, cars,
			argRamp, noRamp)
	}()

	bootStation(t, stations)
	awaitStatus(t, addr, "charging")

	err := stations.Transaction(stationID)
	if err != nil {
		t.Fatal(err)
	}

	const want = "CAR  COMPLETED  FAILED  ENDED\nvan  1          0       0\n"

	got := <-done
	if got.code != exitOK || !strings.Contains(got.stdout, want) {
		t.Errorf(gotResult, got)
	}
}

// startRun starts a fleet of one station that waits for its first boot. The
// channel gives the result of vevse fleet run.
func startRun(
	t *testing.T, addr string, stations *testutil.Stations, steps string,
) <-chan result {
	t.Helper()

	script, prof := scriptFile(t, steps), fleetProfile(t)
	done := make(chan result, countOneTime)

	go func() {
		done <- runCLI(t, argServer, addr, cmdFleet, cmdRun,
			argProfile, prof, argCount, countOne, argScript, script,
			argRamp, noRamp)
	}()

	bootStation(t, stations)

	return done
}

func TestFleetRun_failedSession(t *testing.T) {
	t.Parallel()

	addr, stations := serveStations(t)

	got := <-startRun(t, addr, stations, "wait-for ChargingStarted 10ms")
	if got.code != exitRefused ||
		!strings.Contains(got.stdout, "sessions: 0 completed, 1 failed") {
		t.Errorf(gotResult, got)
	}
}

// Another client stops the fleet. The error says so once.
func TestFleetRun_stoppedByAnother(t *testing.T) {
	t.Parallel()

	addr, stations := serveStations(t)
	done := startRun(t, addr, stations, "wait 1h")

	stopped := runCLI(t, argServer, addr, cmdFleet, cmdStop)
	if stopped.code != exitOK {
		t.Fatalf(gotResult, stopped)
	}

	got := <-done
	if got.code != exitRefused ||
		strings.Count(got.stderr, "no fleet runs") != countOneTime {
		t.Errorf(gotResult, got)
	}
}

func TestFleet_byHand(t *testing.T) {
	t.Parallel()

	addr, stations := serveStations(t)

	fleet := func(args ...string) result {
		return runCLI(t, append([]string{argServer, addr, cmdFleet},
			args...)...)
	}

	got := fleet(cmdStart, argProfile, fleetProfile(t), argCount, countOne,
		argRamp, noRamp, argCSMS, "ws://all/,1.6=ws://old/")
	if got.code != exitOK {
		t.Fatalf(wrong, got)
	}

	bootStation(t, stations)
	awaitStatus(t, addr, "idle")

	for _, args := range [][]string{
		{cmdDo, cmdPlugIn, "--all"},
		{cmdDo, cmdToken, "AABBCCDD", argStation, stationID},
		{cmdSpeed, "10"},
	} {
		got = fleet(args...)
		if got.code != exitOK {
			t.Errorf(errorAndRun, args, got)
		}
	}

	got = fleet("stop", argOutput, outputJSON)

	var state struct {
		Speed    int              `json:"speed"`
		Stations []map[string]any `json:"stations"`
	}

	err := json.Unmarshal([]byte(got.stdout), &state)
	if err != nil {
		t.Fatalf(errorAndRun, err, got)
	}

	const fastest = 10

	if state.Speed != fastest || len(state.Stations) != countOneTime {
		t.Errorf("last state %+v", state)
	}
}

func TestFleetList(t *testing.T) {
	t.Parallel()

	got := runCLI(t, cmdFleet, cmdList, argProfile, fleetProfile(t),
		argCount, "2")
	if got.code != exitOK || got.stdout != "cp001 EC000001\ncp002 EC000002\n" {
		t.Errorf("text: %+v", got)
	}

	got = runCLI(t, cmdFleet, cmdList, argProfile, fleetProfile(t),
		argCount, countOne, argOutput, outputJSON)

	const want = `[{"station_id":"cp001","card":"EC000001",` +
		`"ocpp_version":"1.6"}]` + "\n"

	if got.stdout != want {
		t.Errorf("JSON: %+v", got)
	}
}

// The CSMS address can come with fleet run, and only the server knows the
// safe number of stations.
func TestFleetList_partOfAProfile(t *testing.T) {
	t.Parallel()

	const most = 100

	got := runCLI(t, cmdFleet, cmdList, argCount, "0", argProfile,
		scriptFile(t, `{"ocppVersion":"1.6","stationId":"cp"}`))
	if got.code != exitOK || strings.Count(got.stdout, lineEnd) != most {
		t.Errorf(gotResult, got)
	}
}

func TestFleetList_versions(t *testing.T) {
	t.Parallel()

	versions := func(args ...string) string {
		got := runCLI(t, append([]string{
			cmdFleet, cmdList, argProfile, fleetProfile(t), argCount, "4",
			argOCPP, "1.6, 2.0.1,2.1", argOutput, outputJSON,
		}, args...)...)

		var list []struct {
			Version string `json:"ocpp_version"` //nolint:tagliatelle // .proto
		}

		err := json.Unmarshal([]byte(got.stdout), &list)
		if err != nil {
			t.Fatalf(errorAndRun, err, got)
		}

		text := make([]string, len(list))
		for index, one := range list {
			text[index] = one.Version
		}

		return strings.Join(text, " ")
	}

	const sequence = "1.6 2.0.1 2.1 1.6"
	if got := versions(); got != sequence {
		t.Errorf("in sequence: %s", got)
	}

	const random, seed = "--ocpp-random", "--seed"

	drawn := versions(random, seed, "1")
	if drawn == sequence {
		t.Error("--ocpp-random gives the versions in sequence")
	}

	if again := versions(random, seed, "1"); again != drawn {
		t.Error("the same seed gives other versions")
	}
}

func TestFleetMachine(t *testing.T) {
	t.Parallel()

	got := runCLI(t, argServer, serveFake(t), cmdFleet, "machine")

	const want = "machine: 1 CPUs at 50%, 3.0 of 4.0 GB memory free\n" +
		"safe number of stations: 10\n"

	if got.code != exitOK || got.stdout != want {
		t.Errorf(gotResult, got)
	}
}

func TestFleet_exitCodes(t *testing.T) { //nolint:funlen // a table
	t.Parallel()

	addr, prof := serveFake(t), fleetProfile(t)
	script := scriptFile(t, fleetSteps)
	wrongProfile := scriptFile(t,
		`{"ocppVersion":"1.6","stationId":"no space "}`)

	for name, test := range map[string]struct {
		args []string
		code int
	}{
		"no fleet": {[]string{cmdStatus}, exitRefused},
		"no station named": {
			[]string{cmdDo, cmdPlugIn}, exitUsage,
		},
		"speed is no number":  {[]string{cmdSpeed, "x"}, exitUsage},
		"speed has more text": {[]string{cmdSpeed, "2x"}, exitUsage},
		"output of a list": {
			[]string{cmdList, argProfile, prof, argOutput, wrongFormat},
			exitUsage,
		},
		"endless run": {
			[]string{
				cmdRun, argProfile, prof, argScript, script, "--sessions", "0",
			}, exitUsage,
		},
		"nothing to run": {[]string{cmdRun, argProfile, prof}, exitUsage},
		"an empty script": {
			[]string{cmdRun, argProfile, prof, argScript, ""}, exitUsage,
		},
		"a wrong identity in the list": {
			[]string{cmdList, argProfile, wrongProfile}, exitUsage,
		},
		"too many stations": {
			[]string{cmdList, argProfile, prof, argCount, "101"}, exitUsage,
		},
		"random versions without a seed": {
			[]string{
				cmdList, argProfile, prof, argOCPP, "1.6,2.1",
				"--ocpp-random",
			}, exitUsage,
		},
		"unknown version in the list": {
			[]string{cmdList, argProfile, prof, argOCPP, "3"}, exitUsage,
		},
		"unknown version": {
			[]string{cmdStart, argProfile, prof, argOCPP, "3"}, exitRefused,
		},
		"script file missing": {
			[]string{
				cmdStart, argProfile, prof, argScript, "missing.txt",
			}, exitUsage,
		},
		"wrong random events": {
			[]string{
				cmdStart, argProfile, prof, argScript, script, "--random",
				script,
			}, exitUsage,
		},
		"more than the safe number": {
			[]string{cmdStart, argProfile, prof, argCount, "11"},
			exitRefused,
		},
		"too fast": {
			[]string{cmdStart, argProfile, prof, "--speed", "11"},
			exitRefused,
		},
	} {
		got := runCLI(t, append([]string{argServer, addr, cmdFleet},
			test.args...)...)
		if got.code != test.code {
			t.Errorf("%s: got %+v, want exit %d", name, got, test.code)
		}
	}
}

func TestFleetStart_wrongAddress(t *testing.T) {
	t.Parallel()

	addr, prof := serveFake(t), fleetProfile(t)

	for csmsURL, code := range map[string]int{
		"2.1=ws://b/":             exitRefused, // no station speaks 2.1
		"csms?a=b":                exitRefused,
		"ws://a/?key=1,ws://b/":   exitUsage,
		"1.6=ws://a/,1.6=ws://b/": exitUsage,
	} {
		got := runCLI(t, argServer, addr, cmdFleet, cmdStart, argProfile,
			prof, argCSMS, csmsURL)
		if got.code != code {
			t.Errorf("%s: got %+v, want exit %d", csmsURL, got, code)
		}
	}
}
