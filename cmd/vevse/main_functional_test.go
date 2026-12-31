//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/evcorehq/virtual-evse/internal/testutil"
	"github.com/evcorehq/virtual-evse/machine"
	"github.com/evcorehq/virtual-evse/server"
	"github.com/evcorehq/virtual-evse/station"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/grpc"
)

// The CLI tests run the commands against a gRPC server on a local port,
// whose stations run on the fakes of internal/testutil (docs/testing.md
// section 1).

const (
	profileJSON = `{"ocppVersion":"1.6","stationId":"cp001",` +
		`"csmsUrl":"ws://localhost:8180/","evses":1,` +
		`"connectorType":"cType2","maxCurrentA":32,"vendor":"evcore",` +
		`"model":"virtual-evse","firmwareVersion":"0.1"}`
	fileMode = 0o600

	argServer  = "--server"
	argStation = "--station"
	argOutput  = "--output"
	cmdRun     = "run"
	realTime   = "1"
	wrong      = "%+v"
	cmdVersion = "version"
	cmdStation = "station"
	cmdEVSE    = "evse"
	cmdStart   = "start"
	cmdPlugIn  = "plug-in"
	stationID  = "cp001"
	argProfile = "--profile"
	cmdSpeed   = "speed"
	cmdNetwork = "network"
	cmdFault   = "fault"
	cmdDegrade = "degrade"
	argRelay   = "--relay"
	cmdToken   = "token"
	wrongName  = "halt"

	wrongFormat = "xml"
)

// serveFake serves a server on fakes and returns its address.
func serveFake(t *testing.T) string {
	t.Helper()

	addr, _ := serveStations(t)

	return addr
}

// serveStations serves a server on fakes. It returns its address and the
// fakes.
func serveStations(t *testing.T) (string, *testutil.Stations) {
	t.Helper()

	const (
		half     = 0.5
		gigabyte = 1 << 30
		memory   = 4 * gigabyte
	)

	stations := testutil.NewStations(t.TempDir())

	srv, err := server.New(server.Config{
		NewStation: stations.New,
		Machine: func(context.Context) (machine.Load, error) {
			return machine.Load{
				CPUs: countOneTime, CPU: half,
				Memory: memory, Free: memory - gigabyte,
			}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	var config net.ListenConfig

	listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	grpcServer := grpc.NewServer()
	vevseapi.RegisterStationServiceServer(grpcServer, srv)
	vevseapi.RegisterFleetServiceServer(grpcServer, srv)

	go func() { _ = grpcServer.Serve(listener) }() // ends with Stop

	t.Cleanup(func() {
		_ = srv.StopAll(context.Background()) // the test is over

		grpcServer.Stop()
	})

	return listener.Addr().String(), stations
}

// result is what one command line gave.
type result struct {
	code   int
	stdout string
	stderr string
}

func runCLI(t *testing.T, args ...string) result {
	t.Helper()

	var stdout, stderr bytes.Buffer

	code := run(args, &stdout, &stderr)

	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

func profileFile(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "cp001.json")

	err := os.WriteFile(path, []byte(profileJSON), fileMode)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func TestSession(t *testing.T) {
	t.Parallel()

	addr := serveFake(t)
	steps := [][]string{
		{cmdStation, cmdStart, argProfile, profileFile(t), argRelay},
		{cmdNetwork, "down", argStation, stationID},
		{cmdNetwork, cmdDegrade, argStation, stationID, "--delay", "2s"},
		{cmdNetwork, "up", argStation, stationID},
		{cmdEVSE, cmdPlugIn, argStation, stationID, "--evse", "1"},
		{cmdToken, "present", argStation, stationID, "--id", "AABBCCDD"},
		{
			cmdEVSE, "demand", argStation, stationID, "--current", "10",
			"--phases", "1",
		},
		{cmdEVSE, "pause", argStation, stationID},
		{cmdEVSE, "resume", argStation, stationID},
		{cmdEVSE, "unplug", argStation, stationID},
		{cmdStation, "stop", argStation, stationID},
	}

	for _, step := range steps {
		got := runCLI(t, append([]string{argServer, addr}, step...)...)
		if got.code != exitOK || !strings.HasSuffix(got.stdout, "cp001\n") {
			t.Errorf("%v: %+v", step, got)
		}
	}
}

func TestFaults(t *testing.T) {
	t.Parallel()

	addr := serveFake(t)
	ask := func(args ...string) result {
		return runCLI(t, append([]string{argServer, addr}, args...)...)
	}

	ask(cmdStation, cmdStart, argProfile, profileFile(t), argRelay)

	steps := []struct {
		args []string
		want string
	}{
		{[]string{cmdFault, "kinds"}, "emergency-stop     somebody presses"},
		{
			[]string{cmdFault, "raise", "lock-stuck", argStation, stationID},
			"fault raise cp001\n",
		},
		{
			[]string{cmdFault, cmdList, argStation, stationID},
			"EVSE  FAULT\n1     lock-stuck\n",
		},
		{
			[]string{cmdFault, "clear", argStation, stationID},
			"fault clear cp001\n",
		},
		{[]string{cmdNetwork, cmdStatus, argStation, stationID}, "good\n"},
		{
			[]string{
				cmdNetwork, cmdDegrade, argStation, stationID, "--silent",
				"--rate", "100",
			},
			"network degrade cp001\n",
		},
		{
			[]string{cmdNetwork, cmdStatus, argStation, stationID},
			"rate=100 silent\n",
		},
		{
			[]string{cmdNetwork, "down", argStation, stationID},
			"network down cp001\n",
		},
		{[]string{cmdNetwork, cmdStatus, argStation, stationID}, "down\n"},
	}

	for _, step := range steps {
		got := ask(step.args...)
		if got.code != exitOK || !strings.Contains(got.stdout, step.want) {
			t.Errorf("%v: got %+v, want %q", step.args, got, step.want)
		}
	}
}

func TestStationList(t *testing.T) {
	t.Parallel()

	addr := serveFake(t)
	list := func(args ...string) result {
		return runCLI(t, append([]string{
			argServer, addr, cmdStation, cmdList,
		}, args...)...)
	}

	if got := list(); got.stdout != "no station runs\n" {
		t.Errorf("without a station: %+v", got)
	}

	runCLI(t, argServer, addr, cmdStation, cmdStart, argProfile,
		profileFile(t), argRelay)

	want := "STATION  OCPP  STATE    EVSES  RELAY  FLEET\n" +
		"cp001    1.6   running  1      yes    no\n"
	if got := list(); got.stdout != want {
		t.Errorf("got %+v, want %q", got, want)
	}

	if got := list(argOutput, outputJSON); !strings.Contains(got.stdout,
		`"in_fleet":false`) {
		t.Errorf("JSON: %+v", got)
	}
}

func TestOutputJSON(t *testing.T) {
	t.Parallel()

	addr := serveFake(t)

	started := runCLI(t, argServer, addr, argOutput, outputJSON,
		cmdStation, cmdStart, argProfile, profileFile(t))
	if started.code != exitOK {
		t.Fatalf("%+v", started)
	}

	var got map[string]string

	err := json.Unmarshal([]byte(started.stdout), &got)
	if err != nil || got["result"] != "ok" || got[cmdStation] != stationID {
		t.Errorf("got %q (%v)", started.stdout, err)
	}

	version := runCLI(t, argServer, addr, argOutput, outputJSON, cmdVersion)
	if version.code != exitOK ||
		!strings.Contains(version.stdout, `"api_version":"v1"`) {
		t.Errorf("version: %+v", version)
	}
}

// followed is an output that tells when it has a text.
type followed struct {
	want  string
	text  strings.Builder
	found chan struct{}
}

func (f *followed) Write(data []byte) (int, error) {
	hadText := strings.Contains(f.text.String(), f.want)

	_, _ = f.text.Write(data) // a Builder never fails
	if !hadText && strings.Contains(f.text.String(), f.want) {
		close(f.found)
	}

	return len(data), nil
}

// follow runs a command that ends with the station. It calls push until the
// output has want, stops the station and returns the output.
func follow(
	t *testing.T, addr, command, output, want string, push func(),
) string {
	t.Helper()

	started := runCLI(t, argServer, addr,
		cmdStation, cmdStart, argProfile, profileFile(t))
	if started.code != exitOK {
		t.Fatalf(wrong, started)
	}

	var stderr bytes.Buffer

	stdout := &followed{
		want: want, text: strings.Builder{}, found: make(chan struct{}),
	}
	ended := make(chan int, countOneTime)

	go func() {
		ended <- run([]string{
			argServer, addr, argOutput, output, command, argStation,
			stationID,
		}, stdout, &stderr)
	}()

	awaitText(t, stdout.found, push)

	stopped := runCLI(t, argServer, addr, cmdStation, "stop", argStation,
		stationID)
	if stopped.code != exitOK {
		t.Errorf(wrong, stopped)
	}

	if code := <-ended; code != exitOK {
		t.Errorf("%s: exit %d: %s", command, code, stderr.String())
	}

	return stdout.text.String()
}

func awaitText(t *testing.T, found <-chan struct{}, push func()) {
	t.Helper()

	const (
		pushEvery = 10 * time.Millisecond
		limit     = 10 * time.Second
	)

	late := time.After(limit)

	for {
		push()

		select {
		case <-found:
			return
		case <-time.After(pushEvery):
		case <-late:
			t.Error("the text does not come")

			return
		}
	}
}

func TestEvents(t *testing.T) {
	t.Parallel()

	for output, want := range map[string]string{
		outputText: "2026-12-21T12:00:00Z evse 1 ChargingStarted s1\n",
		outputJSON: `{"evse":1,"name":"ChargingStarted","session_id":"s1",` +
			`"time":"2026-12-21T12:00:00Z"}` + lineEnd,
	} {
		addr, stations := serveStations(t)

		// An event that comes before the command listens is lost.
		got := follow(t, addr, "events", output, want, func() {
			stations.Bus(stationID).Push(testutil.EventsFilter,
				testutil.Event(countOneTime, station.ChargingStarted, "s1"))
		})
		if !strings.HasPrefix(got, want) {
			t.Errorf("%s: got %q, want %q", output, got, want)
		}
	}
}

// The last message is no JSON, which a CSMS can send too.
func TestMessages(t *testing.T) {
	t.Parallel()

	const (
		header = "2026-12-21T12:00:00Z: "
		stamp  = "2026-12-21T12:00:00Z"
	)

	for output, want := range map[string]string{
		outputText: stamp + ` > [2,"1","Heartbeat",{}]` + lineEnd +
			stamp + ` < [3,"1"` + lineEnd,
		outputJSON: `{"time":"` + stamp + `","sent":true,` +
			`"message":[2,"1","Heartbeat",{}]}` + lineEnd +
			`{"time":"` + stamp + `","sent":false,"message":"[3,\"1\""}` +
			lineEnd,
	} {
		addr, stations := serveStations(t)
		log := sync.OnceFunc(func() {
			err := errors.Join(
				stations.LogMessage(stationID, "boot1",
					header+"ChargePoint>CentralSystem Heartbeat",
					`[2,"1","Heartbeat",{}]`),
				stations.LogMessage(stationID, "boot1",
					header+"CentralSystem>ChargePoint  Response", `[3,"1"`),
			)
			if err != nil {
				t.Error(err)
			}
		})

		got := follow(t, addr, "messages", output, want, log)
		if got != want {
			t.Errorf("%s: got %q, want %q", output, got, want)
		}
	}
}

func TestExitCodes(t *testing.T) {
	t.Parallel()

	addr := serveFake(t)
	cases := []struct {
		args []string
		want int
	}{
		{[]string{cmdEVSE, cmdPlugIn, argStation, "nope"}, exitRefused},
		{
			[]string{cmdStation, cmdStart, argProfile, "/no/such/file"},
			exitUsage,
		},
		{[]string{cmdEVSE, cmdPlugIn}, exitUsage},
		{[]string{"no-such-command"}, exitUsage},
		{[]string{argOutput, wrongFormat, cmdVersion}, exitUsage},
		{[]string{argOutput, wrongFormat}, exitUsage},
		{[]string{cmdStation, wrongName}, exitUsage},
		{[]string{cmdEVSE, wrongName}, exitUsage},
		{[]string{cmdToken, wrongName}, exitUsage},
		{[]string{cmdNetwork, wrongName}, exitUsage},
		{[]string{cmdNetwork, cmdDegrade, argStation, stationID}, exitUsage},
		{[]string{cmdFault, "raise", argStation, stationID}, exitUsage},
		{[]string{"tui", "--card", "expired"}, exitUsage},
		{[]string{cmdFleet, wrongName}, exitUsage},
	}

	for _, test := range cases {
		got := runCLI(t, append([]string{argServer, addr}, test.args...)...)
		if got.code != test.want {
			t.Errorf("%v: exit %d, want %d", test.args, got.code, test.want)
		}
	}

	// A closed port: nothing listens.
	got := runCLI(t, argServer, "127.0.0.1:1", cmdVersion)
	if got.code != exitUnreachable {
		t.Errorf("unreachable: exit %d, want %d", got.code, exitUnreachable)
	}
}

// A command that only holds others prints its help.
func TestHelp(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{nil, {cmdStation}, {cmdFleet}} {
		got := runCLI(t, args...)
		if got.code != exitOK || !strings.Contains(got.stdout, cmdStart) {
			t.Errorf("%v: %+v", args, got)
		}
	}
}

func TestServerFromEnvironment(t *testing.T) {
	addr := serveFake(t)
	t.Setenv(serverEnv, addr)

	got := runCLI(t, cmdVersion)
	if got.code != exitOK {
		t.Errorf("%+v", got)
	}
}

func scriptFile(t *testing.T, text string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "session.txt")

	err := os.WriteFile(path, []byte(text), fileMode)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func TestRun(t *testing.T) {
	t.Parallel()

	addr := serveFake(t)

	started := runCLI(t, argServer, addr,
		cmdStation, cmdStart, argProfile, profileFile(t))
	if started.code != exitOK {
		t.Fatalf(wrong, started)
	}

	cases := map[string]struct {
		text   string
		speed  string
		code   int
		stdout string
		stderr string
	}{
		"complete": {
			"plug-in\nwait 100ms\ntoken\ncar-fault\nreboot\nunplug", "10",
			exitOK, "cp001 line 3: token\n", "",
		},
		"an event that does not come": {
			"wait-for ChargingStarted 10ms\nunplug", realTime, exitRefused, "",
			"line 1: wait-for ChargingStarted 10ms: the event did not come",
		},
		"wrong script": {
			"plug-in\ndance", realTime, exitUsage, "", "line 2: invalid script",
		},
		"wrong speed": {"unplug", "11", exitUsage, "", "11 is not 1 to 10"},
	}

	for name, test := range cases {
		got := runCLI(t, argServer, addr, cmdRun, scriptFile(t, test.text),
			argStation, stationID, "--id", "AABBCCDD", "--speed", test.speed)
		if got.code != test.code ||
			!strings.Contains(got.stdout, test.stdout) ||
			!strings.Contains(got.stderr, test.stderr) {
			t.Errorf("%s: %+v", name, got)
		}
	}

	rebooted := runCLI(t, argServer, addr, cmdStation, "reboot", argStation,
		stationID)
	if rebooted.code != exitOK {
		t.Errorf("reboot: %+v", rebooted)
	}
}

func TestRun_noStation(t *testing.T) {
	t.Parallel()

	got := runCLI(t, argServer, serveFake(t), cmdRun,
		scriptFile(t, "plug-in"), argStation, "nope")
	if got.code != exitRefused {
		t.Errorf("got %+v, want exit 1", got)
	}
}
