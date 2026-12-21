//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/evcorehq/virtual-evse/internal/testutil"
	"github.com/evcorehq/virtual-evse/server"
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
	cmdVersion = "version"
	cmdStation = "station"
	cmdEVSE    = "evse"
	cmdStart   = "start"
	cmdPlugIn  = "plug-in"
	stationID  = "cp001"
	argProfile = "--profile"
)

// serveFake serves a server on fakes and returns its address.
func serveFake(t *testing.T) string {
	t.Helper()

	stations := testutil.NewStations(t.TempDir())

	srv, err := server.New(server.Config{NewStation: stations.New})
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

	go func() { _ = grpcServer.Serve(listener) }() // ends with Stop

	t.Cleanup(func() {
		_ = srv.StopAll(context.Background()) // the test is over

		grpcServer.Stop()
	})

	return listener.Addr().String()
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
		{cmdStation, cmdStart, argProfile, profileFile(t)},
		{cmdEVSE, cmdPlugIn, argStation, stationID, "--evse", "1"},
		{"token", "present", argStation, stationID, "--id", "AABBCCDD"},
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

func TestOutputJSON(t *testing.T) {
	t.Parallel()

	addr := serveFake(t)

	started := runCLI(t, argServer, addr, argOutput, "json",
		cmdStation, cmdStart, argProfile, profileFile(t))
	if started.code != exitOK {
		t.Fatalf("%+v", started)
	}

	var got map[string]string

	err := json.Unmarshal([]byte(started.stdout), &got)
	if err != nil || got["result"] != "ok" || got[cmdStation] != stationID {
		t.Errorf("got %q (%v)", started.stdout, err)
	}

	version := runCLI(t, argServer, addr, argOutput, "json", cmdVersion)
	if version.code != exitOK ||
		!strings.Contains(version.stdout, `"api_version":"v1"`) {
		t.Errorf("version: %+v", version)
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
		{[]string{argOutput, "xml", cmdVersion}, exitUsage},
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

func TestServerFromEnvironment(t *testing.T) {
	addr := serveFake(t)
	t.Setenv(serverEnv, addr)

	got := runCLI(t, cmdVersion)
	if got.code != exitOK {
		t.Errorf("%+v", got)
	}
}
